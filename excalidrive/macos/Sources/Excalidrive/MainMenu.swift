import AppKit

/// Native menu bar. Editor commands are forwarded to the web UI via AppDelegate.menuAction.
/// Cut/Copy/Paste must exist as menu items for the clipboard to work inside WKWebView.
enum MainMenu {
    static func build(target: AppDelegate) -> NSMenu {
        let main = NSMenu()

        func submenu(_ title: String, _ items: [NSMenuItem]) {
            let item = NSMenuItem(title: title, action: nil, keyEquivalent: "")
            let menu = NSMenu(title: title)
            items.forEach(menu.addItem)
            item.submenu = menu
            main.addItem(item)
        }

        func web(_ title: String, _ action: String, _ key: String = "", _ mods: NSEvent.ModifierFlags = .command) -> NSMenuItem {
            let item = NSMenuItem(title: title, action: #selector(AppDelegate.menuAction(_:)), keyEquivalent: key)
            item.keyEquivalentModifierMask = mods
            item.representedObject = action
            item.target = target
            return item
        }

        func std(_ title: String, _ action: Selector, _ key: String, _ mods: NSEvent.ModifierFlags = .command) -> NSMenuItem {
            let item = NSMenuItem(title: title, action: action, keyEquivalent: key)
            item.keyEquivalentModifierMask = mods
            return item
        }

        submenu("Excalidrive", [
            std("About Excalidrive", #selector(NSApplication.orderFrontStandardAboutPanel(_:)), ""),
            .separator(),
            std("Hide Excalidrive", #selector(NSApplication.hide(_:)), "h"),
            std("Hide Others", #selector(NSApplication.hideOtherApplications(_:)), "h", [.command, .option]),
            .separator(),
            std("Quit Excalidrive", #selector(NSApplication.terminate(_:)), "q"),
        ])
        submenu("File", [
            web("New Diagram…", "new", "n"),
            web("Choose Folder…", "chooseRoot", "o"),
            .separator(),
            web("Save", "save", "s"),
            web("Save a Copy…", "saveAs", "s", [.command, .shift]),
            web("Export PNG Next to File", "exportPng"),
            .separator(),
            web("Reveal in Finder", "reveal", "r", [.command, .shift]),
            std("Close Window", #selector(NSWindow.performClose(_:)), "w"),
        ])
        // No Undo/Redo items: Excalidraw handles ⌘Z/⇧⌘Z itself.
        submenu("Edit", [
            std("Cut", #selector(NSText.cut(_:)), "x"),
            std("Copy", #selector(NSText.copy(_:)), "c"),
            std("Paste", #selector(NSText.paste(_:)), "v"),
            std("Select All", #selector(NSText.selectAll(_:)), "a"),
        ])
        submenu("View", [
            web("Toggle Sidebar", "toggleSidebar", "b"),
            std("Enter Full Screen", #selector(NSWindow.toggleFullScreen(_:)), "f", [.command, .control]),
        ])
        let windowMenu = NSMenu(title: "Window")
        windowMenu.addItem(std("Minimize", #selector(NSWindow.performMiniaturize(_:)), "m"))
        windowMenu.addItem(std("Zoom", #selector(NSWindow.performZoom(_:)), ""))
        let windowItem = NSMenuItem(title: "Window", action: nil, keyEquivalent: "")
        windowItem.submenu = windowMenu
        main.addItem(windowItem)
        NSApp.windowsMenu = windowMenu
        return main
    }
}
