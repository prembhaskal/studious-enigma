import AppKit
import ExcalidriveCore
@preconcurrency import WebKit

final class AppDelegate: NSObject, NSApplicationDelegate, NSWindowDelegate {
    let settings = Settings()
    private(set) var store: FileStore?
    private var window: NSWindow!
    private var webView: WKWebView!
    private let bridge = Bridge()
    private lazy var webDelegate = WebDelegate(app: self)
    private var webReady = false
    private var pendingOpen: String? // relative path to open once the UI asks for state
    private var receivedOpenEvent = false
    private let env = ProcessInfo.processInfo.environment

    // MARK: Lifecycle

    func applicationWillFinishLaunching(_ notification: Notification) {
        setRoot(settings.root, persist: false)
        NSApp.mainMenu = MainMenu.build(target: self)
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        // Launched as `Excalidrive.app/Contents/MacOS/Excalidrive <path>` rather than via `open`.
        if !receivedOpenEvent {
            let paths = CommandLine.arguments.dropFirst().filter { !$0.hasPrefix("-") }
            if !paths.isEmpty { open(paths.map { URL(fileURLWithPath: $0) }) }
        }
        makeWindow()
        NSApp.activate(ignoringOtherApps: true)
    }

    func application(_ application: NSApplication, open urls: [URL]) {
        receivedOpenEvent = true
        open(urls)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        guard webReady, env["EXCALIDRIVE_SELFTEST"] == nil else { return .terminateNow }
        webView.evaluateJavaScript("window.excalidrive ? window.excalidrive.isDirty() : false") { [weak self] result, _ in
            guard let self, result as? Bool == true else { return sender.reply(toApplicationShouldTerminate: true) }
            let alert = NSAlert()
            alert.messageText = "Save changes before quitting?"
            alert.informativeText = "Your diagram has unsaved changes."
            alert.addButton(withTitle: "Save")
            alert.addButton(withTitle: "Cancel")
            alert.addButton(withTitle: "Discard")
            alert.beginSheetModal(for: self.window) { response in
                switch response {
                case .alertFirstButtonReturn:
                    self.webView.callAsyncJavaScript("return await window.excalidrive.save()", in: nil, in: .page) {
                        sender.reply(toApplicationShouldTerminate: (try? $0.get()) as? Bool == true)
                    }
                case .alertThirdButtonReturn: sender.reply(toApplicationShouldTerminate: true)
                default: sender.reply(toApplicationShouldTerminate: false)
                }
            }
        }
        return .terminateLater
    }

    func windowShouldClose(_ sender: NSWindow) -> Bool {
        NSApp.terminate(nil) // single-window app: closing == quitting, with the unsaved-changes check
        return false
    }

    // MARK: Window

    private func makeWindow() {
        let config = WKWebViewConfiguration()
        let webRoot = Bundle.main.resourceURL!.appendingPathComponent("web")
        config.setURLSchemeHandler(AssetSchemeHandler(webRoot: webRoot), forURLScheme: AssetSchemeHandler.scheme)
        bridge.app = self
        config.userContentController.addScriptMessageHandler(bridge, contentWorld: .page, name: "native")
        if env["EXCALIDRIVE_DEBUG"] != nil || env["EXCALIDRIVE_SELFTEST"] != nil {
            config.userContentController.addUserScript(WKUserScript(
                source: Self.consoleForwarder, injectionTime: .atDocumentStart, forMainFrameOnly: true))
        }

        webView = WKWebView(frame: .zero, configuration: config)
        webView.navigationDelegate = webDelegate
        webView.uiDelegate = webDelegate
        if #available(macOS 13.3, *) { webView.isInspectable = true } // Safari > Develop menu

        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1280, height: 820),
                          styleMask: [.titled, .closable, .miniaturizable, .resizable],
                          backing: .buffered, defer: false)
        window.title = "Excalidrive"
        window.contentView = webView
        window.delegate = self
        window.center()
        window.setFrameAutosaveName("ExcalidriveMain")
        window.makeKeyAndOrderFront(nil)
        webView.load(URLRequest(url: AssetSchemeHandler.startURL))
    }

    func webDidFinishLoad() {
        webReady = true
        if let script = env["EXCALIDRIVE_SELFTEST"] { SelfTest.run(scriptPath: script, webView: webView) }
    }

    func setTitle(_ title: String, edited: Bool) {
        window.title = title
        window.isDocumentEdited = edited
    }

    /// Folder that new downloads (Excalidraw's "Export image" dialog) default to.
    var downloadDirectory: URL? { store?.root }

    // MARK: Root folder & opening

    private func setRoot(_ url: URL?, persist: Bool = true) {
        store = url.map { FileStore(root: $0, backupRoot: Settings.backupDir) }
        if persist { settings.root = url }
    }

    /// Paths from the CLI / Finder: a folder becomes the root; a diagram is opened
    /// (switching the root to its folder if it's outside the current one).
    private func open(_ urls: [URL]) {
        for url in urls {
            var isDir: ObjCBool = false
            guard FileManager.default.fileExists(atPath: url.path, isDirectory: &isDir) else { continue }
            if isDir.boolValue {
                setRoot(url)
                pendingOpen = nil
            } else if url.pathExtension.lowercased() == "excalidraw" {
                if store?.relativePath(of: url) == nil { setRoot(url.deletingLastPathComponent()) }
                pendingOpen = store?.relativePath(of: url)
            }
        }
        if webReady { webView.evaluateJavaScript("window.excalidrive && window.excalidrive.reloadState()") }
        window?.makeKeyAndOrderFront(nil)
    }

    func stateForWeb() -> [String: Any] {
        defer { pendingOpen = nil }
        let recent = settings.recent.compactMap { path -> String? in
            guard FileManager.default.fileExists(atPath: path) else { return nil }
            return store?.relativePath(of: URL(fileURLWithPath: path))
        }
        return ["root": orNull(store?.root.path), "recent": recent,
                "pendingOpen": orNull(pendingOpen), "pngOnSave": settings.pngOnSave]
    }

    func chooseRoot(_ done: @escaping (URL?) -> Void) {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.canCreateDirectories = true
        panel.prompt = "Use Folder"
        panel.message = "Choose the folder to browse (e.g. a folder inside Google Drive › My Drive)"
        panel.directoryURL = store?.root ?? DriveLocator.defaultRoot()
        panel.beginSheetModal(for: window) { [weak self] response in
            guard response == .OK, let url = panel.url else { return done(nil) }
            self?.setRoot(url)
            done(url)
        }
    }

    // MARK: Menu actions (forwarded to the web UI)

    @objc func menuAction(_ sender: NSMenuItem) {
        guard let action = sender.representedObject as? String else { return }
        webView.evaluateJavaScript("window.excalidrive && window.excalidrive.menu('\(action)')")
    }

    private static let consoleForwarder = """
    (() => {
      const send = (level, args) => { try {
        window.webkit.messageHandlers.native.postMessage({ cmd: "log",
          message: level + " " + args.map(a => a instanceof Error ? a.stack : typeof a === "string" ? a : JSON.stringify(a)).join(" ") });
      } catch (_) {} };
      for (const level of ["log", "warn", "error"]) {
        const orig = console[level];
        console[level] = (...args) => { send(level, args); orig.apply(console, args); };
      }
      window.addEventListener("error", e => send("uncaught", [e.message + " @ " + e.filename + ":" + e.lineno]));
      window.addEventListener("unhandledrejection", e => send("unhandled", [String(e.reason && e.reason.stack || e.reason)]));
    })();
    """
}
