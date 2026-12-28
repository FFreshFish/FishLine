import SwiftUI
import WidgetKit

/// The switch for Control Center, which may also go on the Lock Screen and
/// the Action button. Its words are the system's language, as those around it.
@available(iOS 18.0, *)
struct TakeoverControl: ControlWidget {
    var body: some ControlWidgetConfiguration {
        StaticControlConfiguration(kind: "com.fishline.app.takeover", provider: Provider()) { now in
            ControlWidgetToggle("FishLine", isOn: now.takeover.isOn, action: SetTakeover()) { isOn in
                if now.takeover == .failed, !isOn {
                    // iOS shows no error of a switch: the status is what it
                    // says beside Control Center's top.
                    label("Didn't start").controlWidgetStatus("The VPN did not start. Open FishLine and try again there.")
                } else {
                    label(now.takeover == .missing ? "Open FishLine first" : isOn ? "Taking over" : "Off")
                        .controlWidgetActionHint(isOn ? "Turn off" : "Turn on")
                }
            }
            .tint(now.accent)
        }
        .displayName("Takeover")
        .description("Turns FishLine's VPN on and off.")
    }

    private func label(_ words: LocalizedStringKey) -> some View {
        Label { Text(words) } icon: { Image("fishline") }
    }

    struct Now {
        let takeover: Takeover
        /// The user's theme color, as on light paper: the switch is white
        /// when on.
        let accent: Color
    }

    struct Provider: ControlValueProvider {
        /// As the gallery shows it.
        var previewValue: Now { now(.on) }
        func currentValue() async throws -> Now { now(await Takeover.now()) }

        private func now(_ takeover: Takeover) -> Now { Now(takeover: takeover, accent: Shown.saved()?.light.accent.color ?? .green) }
    }
}
