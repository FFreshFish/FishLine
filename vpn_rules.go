package main

// App rules and the list of apps that skip FishLine, on Android: an app on
// the list connects outside the VPN, where no rule sees it. As the Flutter
// app did (mobile/flutter/lib/pages/routing.dart, docs/platform-parity.md),
// a rule for an app on the saved list is refused, and one whose app was
// put on the list afterwards is marked.

import (
	"fmt"
	"slices"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
)

// vpnExcludes is whether the list keeps apps out of the VPN: Android's
// alone. Tests turn it on.
var vpnExcludes = onAndroid

// excludedApps is the saved list of apps that skip FishLine, which the
// running VPN takes up when it next starts; nil where there is none.
func excludedApps(s settings.Settings) []string {
	if !vpnExcludes {
		return nil
	}
	return s.VPNExcluded
}

// appSkipsFishLine says whether r is a rule for an app on excluded: from the
// VPN's next start no rule sees that app's traffic.
func appSkipsFishLine(r routes.UserRule, excluded []string) bool {
	return r.Kind == routes.KindApp && slices.Contains(excluded, r.Value)
}

// skipsFishLineErr is why a rule for app name, on the list, is refused.
func skipsFishLineErr(name string) error {
	return fmt.Errorf(i18n.T("%s 已设为不走 FishLine（设置 ›「不走 FishLine 的 App」），重新连接 VPN 后它的连接不经过 FishLine，这条规则不会生效。先在那里打开它。",
		"%s is set to skip FishLine (Settings › Apps that skip FishLine): once the VPN reconnects its connections bypass FishLine and this rule would not match. Turn it on there first."), name)
}

// skipsFishLineWord marks a rule whose app was put on the list after it.
func skipsFishLineWord() string {
	return i18n.T("已设为不走 FishLine，重新连接后规则不生效", "Set to skip FishLine; rule stops matching after a reconnect")
}

// appRuleRoute is the route group of the rule for app pkg, if one has one:
// putting the app on the list says that rule stops matching.
func appRuleRoute(rules []routes.UserRule, pkg string) (string, bool) {
	for _, r := range rules {
		if r.Kind == routes.KindApp && r.Value == pkg {
			return r.Route, true
		}
	}
	return "", false
}
