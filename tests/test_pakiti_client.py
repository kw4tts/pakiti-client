"""Tests for the native Python pakiti-client.

Run them without installing anything (no virtualenv, no pytest) with:

    python3 -m unittest discover -s tests -v

The tests never rely on the configuration of the machine they run on: package
managers are replaced by small fake commands, OS detection reads fake release
files and reports are sent to a local HTTP server.
"""

import io
import os
import shutil
import subprocess
import tempfile
import threading
from types import ModuleType
import unittest
from contextlib import redirect_stderr, redirect_stdout
from http.server import BaseHTTPRequestHandler, HTTPServer
from unittest import mock

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CLIENT_PATH = os.path.join(ROOT, "src", "pakiti-client")


def load_client():
    """Execute src/pakiti-client as a module (without leaving a bytecode cache)."""
    with open(CLIENT_PATH, encoding="utf-8") as handle:
        source = handle.read()
    # a real module object, so that mock.patch.object() works on its attributes
    module = ModuleType("pakiti_client")
    module.__dict__["__file__"] = CLIENT_PATH
    exec(compile(source, CLIENT_PATH, "exec"), module.__dict__)  # noqa: S102
    return module


CLIENT = load_client()


class ClientTestCase(unittest.TestCase):
    """Base class resetting the global state and providing a scratch directory."""

    def setUp(self):
        CLIENT.OPTION.clear()
        self.tmp = tempfile.mkdtemp(prefix="pakiti-test-")
        self.addCleanup(shutil.rmtree, self.tmp, True)

    def fake(self, name, content, executable=True):
        path = os.path.join(self.tmp, name)
        with open(path, "w", encoding="utf-8") as handle:
            handle.write("#!/bin/sh\n" + content)
        os.chmod(path, 0o755 if executable else 0o644)
        return path

    def path(self, name):
        return os.path.join(self.tmp, name)

    def data_file(self, name, content):
        """A plain data file (not an executable fake command)."""
        path = self.path(name)
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(content)
        return path

    def run_main(self, *argv):
        """Run CLIENT.main() with captured output, returning (code, out, err)."""
        out = io.BytesIO()
        err = io.StringIO()
        with mock.patch.object(CLIENT.sys, "stdout") as stdout:
            stdout.buffer = out
            stdout.isatty.return_value = False
            with mock.patch.object(CLIENT.sys, "stderr", err):
                code = CLIENT.main(list(argv))
        return code, out.getvalue(), err.getvalue()


#
# helpers
#


class TestHelpers(ClientTestCase):
    def test_strip(self):
        self.assertEqual(CLIENT.strip(None), "")
        self.assertEqual(CLIENT.strip("  a \t b\n\n"), "a b")
        self.assertEqual(CLIENT.strip("caf\xe9 \x01r\x7f"), "caf r")
        self.assertEqual(CLIENT.strip("x\x01y"), "xy")

    def test_which_uses_hardcoded_path(self):
        self.assertIn(CLIENT.which("ls"), ("/bin/ls", "/usr/bin/ls"))
        self.assertIsNone(CLIENT.which("this-command-does-not-exist"))

    def test_output(self):
        self.assertEqual(CLIENT.output("echo", "hello"), "hello\n")
        self.assertEqual(CLIENT.output1("echo", "hello"), "hello")
        with self.assertRaises(CLIENT.PakitiError):
            CLIENT.output1("true")

    def test_output_failure(self):
        script = self.fake("fail", "echo boom >&2; exit 3\n")
        stderr = io.StringIO()
        with redirect_stderr(stderr):
            with self.assertRaises(CLIENT.PakitiError) as raised:
                CLIENT.output(script)
        self.assertIn("boom", stderr.getvalue())
        self.assertIn("failed: 3", str(raised.exception))

    def test_read_write_file(self):
        target = self.path("file")
        CLIENT.write_file(target, "contents")
        self.assertEqual(CLIENT.read_file(target), "contents")
        self.assertEqual(CLIENT.read_file1(target), "contents")
        with self.assertRaises(CLIENT.PakitiError):
            CLIENT.read_file1(self.data_file("blank", " \n\t\n"))
        with self.assertRaises(CLIENT.PakitiError):
            CLIENT.read_file(self.path("missing"))


#
# report generation
#


class TestReport(ClientTestCase):
    def test_format_report(self):
        data = {"version": "1", "host": "h", "packages": "a\t1\tx86_64\n"}
        self.assertEqual(
            CLIENT.format_report(data), "#\nhost: h\nversion: 1\n#\na\t1\tx86_64\n#\n"
        )
        self.assertEqual(CLIENT.format_report({"version": "1"}), "#\nversion: 1\n")

    def test_parse_os_release(self):
        content = 'NAME="Rocky Linux"\nVERSION_ID="9.3"\nID=rocky\n'
        self.assertEqual(CLIENT.parse_os_release(content), "Rocky Linux 9.3")

    def test_find_cpu(self):
        content = "processor : 0\nmodel name : Intel Core\nmodel name : Intel Core\n"
        with mock.patch("builtins.open", mock.mock_open(read_data=content)):
            self.assertEqual(CLIENT.find_cpu(), "Intel Core")
        with mock.patch("builtins.open", mock.mock_open(read_data="processor : 0\n")):
            self.assertIsNone(CLIENT.find_cpu())
        with mock.patch("builtins.open", side_effect=OSError("missing")):
            self.assertIsNone(CLIENT.find_cpu())

    def test_add_site(self):
        self.assertEqual(
            CLIENT.add_site("#\nhost: h\n#\na\t1\tx\n#\n", "CERN"),
            "#\nhost: h\nsite: CERN\n#\na\t1\tx\n#\n",
        )
        self.assertEqual(
            CLIENT.add_site("#\nhost: h\nsite: old\n#\n", "new"),
            "#\nhost: h\nsite: new\n#\n",
        )

    def test_parse_config(self):
        config = self.fake(
            "config",
            "# a comment\n"
            "\n"
            "url = http://some.where/report\n"
            "site = CERN\n"
            "bogus = ignored\n"
            "encrypt = <<EOT\n"
            "-----BEGIN CERTIFICATE-----\n"
            "AAAA\n"
            "-----END CERTIFICATE-----\n"
            "EOT\n"
            "tag = after\n",
        )
        stderr = io.StringIO()
        with redirect_stderr(stderr):
            CLIENT.parse_config(config)
        self.assertEqual(CLIENT.OPTION["url"], "http://some.where/report")
        self.assertEqual(CLIENT.OPTION["site"], "CERN")
        self.assertEqual(
            CLIENT.OPTION["encrypt"],
            "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n",
        )
        self.assertEqual(CLIENT.OPTION["tag"], "after")
        self.assertNotIn("bogus", CLIENT.OPTION)
        self.assertIn("unexpected configuration option: bogus", stderr.getvalue())

    def test_parse_config_missing_heredoc(self):
        config = self.fake("config", "encrypt = <<EOT\nabc\n")
        with self.assertRaises(CLIENT.PakitiError):
            CLIENT.parse_config(config)


#
# package managers
#


class TestPackages(ClientTestCase):
    def test_rpm(self):
        script = self.fake(
            "rpm",
            "printf 'bash\\t(none):5.2-1\\tx86_64\\n"
            "zsh\\t0:5.9-1\\tx86_64\\n"
            "gpg-pubkey\\t0:abc-1\\tnoarch\\n'\n",
        )
        data = {"arch": "x86_64"}
        CLIENT.OPTION["rpm"] = script
        CLIENT.find_packages(data)
        self.assertEqual(data["packager"], "rpm")
        self.assertEqual(
            data["packages"], "bash\t0:5.2-1\tx86_64\nzsh\t0:5.9-1\tx86_64\n"
        )

    def test_dpkg(self):
        script = self.fake(
            "dpkg-query",
            "printf 'install ok installed=libc6\\t2.36-9\\tamd64\\n"
            "deinstall ok config-files=old\\t1.0\\tall\\n"
            "install ok installed=zsh\\t5.9-4\\tamd64\\n'\n",
        )
        data = {"arch": "amd64"}
        CLIENT.OPTION["dpkg-query"] = script
        CLIENT.find_packages(data)
        self.assertEqual(data["packager"], "dpkg")
        self.assertEqual(
            data["packages"], "libc6\t2.36-9\tamd64\nzsh\t5.9-4\tamd64\n"
        )

    def test_pkg(self):
        script = self.fake("pkg", "printf 'bash-5.2.15_1 GNU bash\\nzsh-5.9 sane\\n'\n")
        data = {"arch": "amd64"}
        CLIENT.OPTION["pkg"] = script
        CLIENT.find_packages(data)
        self.assertEqual(data["packager"], "pkg")
        self.assertEqual(data["packages"], "bash\t5.2.15_1\tamd64\nzsh\t5.9\tamd64\n")

    def test_svmon(self):
        script = self.fake("svmon", "printf 'site\\tendpoint\\tOS\\tcomp\\tparam\\n'\n")
        data = {}
        CLIENT.OPTION["svmonreport"] = 1
        CLIENT.OPTION["svmon"] = script
        CLIENT.find_packages(data)
        self.assertEqual(data["packager"], "svmon")
        self.assertEqual(data["packages"], "{[site\tendpoint\tOS\tcomp\tparam]\n}")

    def test_svmon_missing(self):
        CLIENT.OPTION["svmonreport"] = 1
        with self.assertRaises(CLIENT.PakitiError):
            CLIENT.find_packages({})

    def test_fallback_when_first_manager_fails(self):
        CLIENT.OPTION.update(
            {
                "rpm": self.fake("rpm", "exit 1\n"),
                "dpkg-query": self.fake(
                    "dpkg-query",
                    "printf 'install ok installed=libc6\\t2.36-9\\tamd64\\n'\n",
                ),
            }
        )
        data = {"arch": "amd64"}
        CLIENT.find_packages(data)
        self.assertEqual(data["packager"], "dpkg")

    def test_unknown(self):
        with self.assertRaises(CLIENT.PakitiError):
            CLIENT.find_packages({})


#
# host / system detection
#


class TestDetection(ClientTestCase):
    def test_find_host_from_option(self):
        CLIENT.OPTION["host"] = "example.org"
        data = {}
        CLIENT.find_host(data)
        self.assertEqual(data["host"], "example.org")

    def test_find_host_from_uname(self):
        CLIENT.OPTION["uname"] = self.fake("uname", "echo node1.example.org\n")
        data = {}
        CLIENT.find_host(data)
        self.assertEqual(data["host"], "node1.example.org")

    def test_find_host_from_hostname(self):
        CLIENT.OPTION["hostname"] = self.fake(
            "hostname", 'case "$1" in --fqdn) echo node.example.org;; esac\n'
        )
        data = {}
        CLIENT.find_host(data)
        self.assertEqual(data["host"], "node.example.org")

    def test_find_host_unknown(self):
        with self.assertRaises(CLIENT.PakitiError):
            CLIENT.find_host({})

    def test_find_system_redhat_release(self):
        CLIENT.OPTION["uname"] = self.fake("uname", "echo fake\n")

        def fake_open(path, *args, **kwargs):
            if path == "/etc/redhat-release":
                return io.StringIO("Rocky Linux release 9.3 (Blue Onyx)\n")
            raise OSError(path)

        with mock.patch("os.path.isfile", side_effect=lambda p: p == "/etc/redhat-release"), (
            mock.patch("builtins.open", side_effect=fake_open)
        ), mock.patch.object(CLIENT, "find_cpu", return_value=None):
            data = {}
            CLIENT.find_system(data)
        self.assertEqual(data["system"], "Rocky Linux release 9.3 (Blue Onyx)")
        self.assertEqual(data["kernel"], "fake")
        self.assertEqual(data["arch"], "fake")

    def test_find_system_os_release(self):
        CLIENT.OPTION["uname"] = self.fake("uname", "echo fake\n")

        def fake_open(path, *args, **kwargs):
            if path == "/etc/os-release":
                return io.StringIO('NAME="Debian GNU/Linux"\nVERSION_ID="12"\n')
            raise OSError(path)

        with mock.patch("os.path.isfile", side_effect=lambda p: p == "/etc/os-release"), (
            mock.patch("builtins.open", side_effect=fake_open)
        ), mock.patch.object(CLIENT, "find_cpu", return_value="Some CPU"):
            data = {}
            CLIENT.find_system(data)
        self.assertEqual(data["system"], "Debian GNU/Linux 12")
        self.assertEqual(data["cpu"], "Some CPU")

    def test_find_system_suse(self):
        def fake_open(path, *args, **kwargs):
            if path == "/etc/SuSE-release":
                return io.StringIO("openSUSE 13.2 (Harlequin)\nVERSION = 13.2\n")
            raise OSError(path)

        with mock.patch("os.path.isfile", side_effect=lambda p: p == "/etc/SuSE-release"), (
            mock.patch("builtins.open", side_effect=fake_open)
        ), mock.patch.object(CLIENT, "find_cpu", return_value=None):
            data = {}
            CLIENT.find_system(data)
        self.assertEqual(data["system"], "openSUSE 13.2 (Harlequin)")

    def test_find_system_lsb_release(self):
        lsb = self.fake(
            "lsb_release",
            'case "$1" in -i) echo "Distributor ID: Ubuntu";; -r) echo "Release: 22.04";; esac\n',
        )
        CLIENT.OPTION["lsb_release"] = lsb
        with mock.patch("os.path.isfile", return_value=False), mock.patch.object(
            CLIENT, "find_cpu", return_value=None
        ), mock.patch("sys.platform", "linux"):
            data = {}
            CLIENT.find_system(data)
        self.assertEqual(data["system"], "Ubuntu 22.04")

    def test_find_system_unknown(self):
        with mock.patch("os.path.isfile", return_value=False), mock.patch.object(
            CLIENT, "find_cpu", return_value=None
        ), mock.patch("sys.platform", "linux"):
            with self.assertRaises(CLIENT.PakitiError):
                CLIENT.find_system({})


#
# command line
#


class TestCommandLine(ClientTestCase):
    def test_parse_command_line(self):
        parsed, rest = CLIENT.parse_command_line(
            ["-i", "-", "--mode=store-only", "-s", "--no-protocol-version", "extra"]
        )
        self.assertEqual(parsed["input"], "-")
        self.assertEqual(parsed["mode"], "store-only")
        self.assertTrue(parsed["svmonreport"])
        self.assertTrue(parsed["no-protocol-version"])
        self.assertEqual(rest, ["extra"])

    def test_parse_command_line_short_value(self):
        parsed, rest = CLIENT.parse_command_line(["-i-", "-r5", "--host=x"])
        self.assertEqual(parsed["input"], "-")
        self.assertEqual(parsed["rndsleep"], "5")
        self.assertEqual(parsed["host"], "x")
        self.assertEqual(rest, [])

    def test_parse_command_line_errors(self):
        with self.assertRaises(CLIENT.UsageError):
            CLIENT.parse_command_line(["--bogus"])
        with self.assertRaises(CLIENT.UsageError):
            CLIENT.parse_command_line(["--host"])
        with self.assertRaises(CLIENT.UsageError):
            CLIENT.parse_command_line(["-Z"])

    def test_help(self):
        out = io.StringIO()
        with redirect_stdout(out):
            with self.assertRaises(SystemExit) as raised:
                CLIENT.init(["--help"])
        self.assertEqual(raised.exception.code, 1)
        self.assertIn("usage:", out.getvalue())
        with redirect_stdout(io.StringIO()):
            with self.assertRaises(SystemExit):
                CLIENT.init(["-?"])

    def test_manual(self):
        out = io.StringIO()
        with redirect_stdout(out):
            with self.assertRaises(SystemExit) as raised:
                CLIENT.init(["-m"])
        self.assertEqual(raised.exception.code, 0)
        self.assertIn("--no-protocol-version", out.getvalue())

    def test_usage_error(self):
        code, _, stderr = self.run_main("--bogus")
        self.assertEqual(code, 2)
        self.assertIn("Unknown option", stderr)

    def test_unexpected_argument(self):
        code, _, stderr = self.run_main("stray")
        self.assertEqual(code, 2)
        self.assertIn("unexpected argument: stray", stderr)

    def test_config_then_command_line(self):
        config = self.fake("config", "host = from-config\nsite = CERN\n")
        with mock.patch.object(CLIENT, "which", return_value=None):
            CLIENT.init(["--conf", config, "--host", "from-cli", "--url", "http://x"])
        self.assertEqual(CLIENT.OPTION["host"], "from-cli")
        self.assertEqual(CLIENT.OPTION["site"], "CERN")
        self.assertEqual(CLIENT.OPTION["url"], "http://x")

    def test_rndsleep_requires_number(self):
        with self.assertRaises(CLIENT.UsageError):
            CLIENT.init(["--rndsleep", "soon"])

    def test_encrypt_requires_cryptography(self):
        with mock.patch.object(CLIENT, "cryptography", None), mock.patch.object(
            CLIENT, "which", return_value=None
        ):
            with self.assertRaises(CLIENT.PakitiError) as raised:
                CLIENT.init(["--encrypt", "cert.pem"])
        self.assertIn("cryptography", str(raised.exception))

    def test_encrypt_from_config(self):
        config = self.fake("config", "encrypt = /etc/pakiti-cert.pem\n")
        with mock.patch.object(CLIENT, "which", return_value=None):
            CLIENT.init(["--config", config])
        self.assertEqual(CLIENT.OPTION["encrypt"], "/etc/pakiti-cert.pem")


#
# encryption
#


@unittest.skipUnless(
    CLIENT.cryptography is not None, "cryptography module not available"
)
class EncryptionTestCase(ClientTestCase):
    """Base class generating a throwaway certificate/key pair with openssl."""

    def setUp(self):
        super().setUp()
        self.openssl = shutil.which("openssl")
        if not self.openssl:
            self.skipTest("openssl command not available")
        self.key = self.path("key.pem")
        self.cert = self.path("cert.pem")
        subprocess.run(
            [
                self.openssl,
                "req",
                "-x509",
                "-newkey",
                "rsa:2048",
                "-nodes",
                "-keyout",
                self.key,
                "-out",
                self.cert,
                "-days",
                "2",
                "-subj",
                "/CN=Pakiti Test/O=CESNET",
            ],
            check=True,
            capture_output=True,
        )

    def decrypt(self, body):
        result = subprocess.run(
            [
                self.openssl,
                "smime",
                "-decrypt",
                "-inform",
                "DER",
                "-inkey",
                self.key,
            ],
            input=body,
            check=True,
            capture_output=True,
        )
        return result.stdout


class TestEncrypt(EncryptionTestCase):
    def test_load_certificates_from_file(self):
        certificates = CLIENT.load_certificates(self.cert)
        self.assertEqual(len(certificates), 1)

    def test_load_certificates_inline(self):
        pem = CLIENT.read_file(self.cert)
        self.assertEqual(len(CLIENT.load_certificates(pem)), 1)

    def test_load_certificates_invalid(self):
        with self.assertRaises(CLIENT.PakitiError):
            CLIENT.load_certificates(self.path("missing.pem"))
        with self.assertRaises(CLIENT.PakitiError):
            CLIENT.load_certificates("not a certificate")

    def test_encrypt_round_trip(self):
        CLIENT.OPTION["encrypt"] = self.cert
        body = CLIENT.encrypt_report("#\nhost: h\n")
        self.assertIsInstance(body, bytes)
        self.assertTrue(body.startswith(b"\x30\x82"))  # DER SEQUENCE
        self.assertEqual(self.decrypt(body), b"#\nhost: h\n")

    def test_encrypt_round_trip_inline(self):
        CLIENT.OPTION["encrypt"] = CLIENT.read_file(self.cert)
        body = CLIENT.encrypt_report("#\nhost: h\n")
        self.assertEqual(self.decrypt(body), b"#\nhost: h\n")

    def test_encrypt_to_file(self):
        report = "#\nhost: h\n#\na\t1\tx\n#\n"
        source = self.data_file("input", report)
        output = self.path("out")
        code, _, err = self.run_main(
            "-i", source, "-o", output, "--encrypt", self.cert
        )
        self.assertEqual(code, 0, err)
        with open(output, "rb") as handle:
            self.assertEqual(self.decrypt(handle.read()), report.encode())


#
# full runs
#


class TestMain(ClientTestCase):
    def test_report_to_stdout(self):
        report = "#\nhost: h\n#\na\t1\tx\n#\n"
        source = self.data_file("input", report)
        code, out, _ = self.run_main("-i", source)
        self.assertEqual(code, 0)
        self.assertEqual(out, report.encode())

    def test_report_to_file_with_site(self):
        source = self.data_file("input", "#\nhost: h\n#\n#\na\t1\tx\n#\n")
        output = self.path("out")
        code, _, _ = self.run_main("-i", source, "-o", output, "--site", "CERN")
        self.assertEqual(code, 0)
        self.assertEqual(
            CLIENT.read_file(output), "#\nhost: h\nsite: CERN\n#\n#\na\t1\tx\n#\n"
        )

    def test_report_from_stdin(self):
        source = self.data_file("input", "#\nhost: h\n#\n")
        out = io.BytesIO()
        with mock.patch.object(CLIENT.sys, "stdin") as stdin, mock.patch.object(
            CLIENT.sys, "stdout"
        ) as stdout:
            stdin.buffer = io.BytesIO(b"#\nhost: h\n#\n")
            stdout.buffer = out
            stdout.isatty.return_value = False
            code = CLIENT.main(["-i", "-"])
        self.assertEqual(code, 0)
        self.assertEqual(out.getvalue(), b"#\nhost: h\n#\n")
        del source

    def test_full_report(self):
        rpm = self.fake(
            "rpm",
            "printf 'bash\\t(none):5.2-1\\tx86_64\\nzsh\\t0:5.9-1\\tx86_64\\n'\n",
        )
        uname = self.fake(
            "uname",
            'case "$1" in -n) echo node1;; -r) echo 6.1.0-test;; -m) echo x86_64;; esac\n',
        )
        data_files = {"/etc/redhat-release": "TestOS release 1\n"}

        real_open = open

        def fake_open(path, *args, **kwargs):
            if path in data_files:
                return io.StringIO(data_files[path])
            return real_open(path, *args, **kwargs)

        output = self.path("out")
        with mock.patch("os.path.isfile", side_effect=lambda p: p in data_files), (
            mock.patch("builtins.open", side_effect=fake_open)
        ), mock.patch.object(CLIENT, "find_cpu", return_value="Test CPU"):
            code, _, err = self.run_main(
                "--rpm",
                rpm,
                "--uname",
                uname,
                "--site",
                "CERN",
                "--tag",
                "tests",
                "-o",
                output,
            )
        self.assertEqual(code, 0, err)
        report = CLIENT.read_file(output)
        self.assertEqual(
            report,
            "#\n"
            "arch: x86_64\n"
            "cpu: Test CPU\n"
            "host: node1\n"
            "kernel: 6.1.0-test\n"
            "packager: rpm\n"
            "site: CERN\n"
            "system: TestOS release 1\n"
            "tag: tests\n"
            "version: 1\n"
            "#\n"
            "bash\t0:5.2-1\tx86_64\n"
            "zsh\t0:5.9-1\tx86_64\n"
            "#\n",
        )

    def test_missing_package_manager_is_an_error(self):
        code, _, stderr = self.run_main(
            "--uname", self.fake("uname", "echo fake\n"), "--host", "node1"
        )
        self.assertEqual(code, 1)
        self.assertIn("package manager unknown", stderr)
        del stderr


#
#
# sending
#


class RecordingHandler(BaseHTTPRequestHandler):
    received = []

    def do_POST(self):
        length = int(self.headers.get("Content-Length", 0))
        type(self).received.append((self.path, self.rfile.read(length)))
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"OK\n")

    def log_message(self, *args):
        pass


class TestSend(ClientTestCase):
    def setUp(self):
        super().setUp()
        RecordingHandler.received = []
        self.server = HTTPServer(("127.0.0.1", 0), RecordingHandler)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.addCleanup(self.server.server_close)
        self.addCleanup(self.server.shutdown)
        self.url = f"http://127.0.0.1:{self.server.server_port}/report"
        self.report = "#\nhost: h\n#\na\t1\tx\n#\n"
        self.source = self.data_file("input", self.report)

    def test_send_with_query_string(self):
        out = io.StringIO()
        with mock.patch.object(CLIENT.sys, "stdout", out), mock.patch.object(
            CLIENT.sys, "stderr", io.StringIO()
        ):
            code = CLIENT.main(
                ["--url", self.url, "--mode", "store-only", "-i", self.source]
            )
        self.assertEqual(code, 0)
        self.assertEqual(out.getvalue(), "OK\n")
        self.assertEqual(
            RecordingHandler.received,
            [("/report?mode=store-only&protocol=5", self.report.encode())],
        )

    def test_send_with_protocol_version_only(self):
        self.run_main("--url", self.url, "-i", self.source)
        self.assertEqual(RecordingHandler.received[0][0], "/report?protocol=5")

    def test_send_no_protocol_version(self):
        self.run_main("--url", self.url, "--no-protocol-version", "-i", self.source)
        self.assertEqual(RecordingHandler.received[0][0], "/report")

    def test_send_report_body(self):
        self.run_main("--url", self.url, "-i", self.source)
        self.assertEqual(RecordingHandler.received[0][1], self.report.encode())

    def test_send_failure(self):
        code, _, stderr = self.run_main(
            "--url", "http://127.0.0.1:1/report", "-i", self.source
        )
        self.assertEqual(code, 1)
        self.assertIn("cannot send report", stderr)

    def test_send_output_and_url(self):
        out = self.path("out")
        self.run_main("--url", self.url, "-i", self.source, "-o", out)
        self.assertEqual(CLIENT.read_file(out), self.report)
        self.assertEqual(RecordingHandler.received[0][1], self.report.encode())

    def test_send_and_encrypt(self):
        if CLIENT.cryptography is None or not shutil.which("openssl"):
            self.skipTest("cryptography or openssl not available")
        key = self.path("key.pem")
        cert = self.path("cert.pem")
        subprocess.run(
            [
                shutil.which("openssl"),
                "req",
                "-x509",
                "-newkey",
                "rsa:2048",
                "-nodes",
                "-keyout",
                key,
                "-out",
                cert,
                "-days",
                "2",
                "-subj",
                "/CN=Pakiti Test/O=CESNET",
            ],
            check=True,
            capture_output=True,
        )
        self.run_main("--url", self.url, "-i", self.source, "--encrypt", cert)
        body = RecordingHandler.received[0][1]
        self.assertTrue(body.startswith(b"\x30\x82"))
        result = subprocess.run(
            [shutil.which("openssl"), "smime", "-decrypt", "-inform", "DER", "-inkey", key],
            input=body,
            check=True,
            capture_output=True,
        )
        self.assertEqual(result.stdout, self.report.encode())


if __name__ == "__main__":
    unittest.main()
