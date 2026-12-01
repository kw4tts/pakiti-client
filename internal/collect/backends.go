// Package collect: package-database adapters for the collectors.
//
// The four back-ends register themselves with internal/pkg from init(); this file pulls them
// in so that `import "internal/collect"` is enough to make selection work.
package collect

import (
	_ "github.com/CESNET/pakiti-client/internal/pkg/bsdpkg"
	_ "github.com/CESNET/pakiti-client/internal/pkg/deb"
	_ "github.com/CESNET/pakiti-client/internal/pkg/rpm"
	_ "github.com/CESNET/pakiti-client/internal/pkg/svmon"
)
