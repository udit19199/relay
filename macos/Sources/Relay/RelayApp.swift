import RelayCore
import SwiftUI

@main
struct RelayApp: App {
    @StateObject private var model: AppModel

    init() {
        let appModel = AppModel.live()
        _model = StateObject(wrappedValue: appModel)
        Task { await appModel.startBackgroundUsageRefresh() }
    }

    var body: some Scene {
        MenuBarExtra {
            MenuPanelView(model: model)
        } label: {
            Text(menuTitle)
        }
        .menuBarExtraStyle(.window)
    }

    private var menuTitle: String {
        if let percent = model.pooledUsage(at: Date()).fiveHour?.remainingPercent { return "\(percent)%" }
        return "Relay"
    }
}
