// SPDX-License-Identifier: MIT
import RelayCore
import SwiftUI

@main
struct RelayApp: App {
    @StateObject private var model: AppModel

    init() {
        _model = StateObject(wrappedValue: AppModel.live())
    }

    var body: some Scene {
        MenuBarExtra {
            MenuPanelView(model: model)
                .frame(width: 430, height: 540)
                .task { await model.startBackgroundUsageRefresh() }
        } label: {
            Text(menuTitle)
        }
        .menuBarExtraStyle(.window)
    }

    private var menuTitle: String {
        let pool = model.pooledUsage(at: Date())
        if let percent = pool.fiveHour?.remainingPercent { return "\(percent)%" }
        if let percent = pool.weekly?.remainingPercent { return "\(percent)%" }
        return "Relay"
    }
}
