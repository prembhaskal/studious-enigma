import AppKit
import ExcalidriveCore
@preconcurrency import WebKit

/// Handles `window.webkit.messageHandlers.native.postMessage({cmd, ...})` from the web UI.
/// Every call resolves (or rejects) the JS promise exactly once.
final class Bridge: NSObject, WKScriptMessageHandlerWithReply {
    weak var app: AppDelegate?
    /// File I/O runs off the main thread (Drive may need to download a file first),
    /// serialised so two saves can never interleave.
    private let io = DispatchQueue(label: "excalidrive.io")

    typealias Reply = (Any?, String?) -> Void

    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage,
                               replyHandler: @escaping Reply) {
        guard let app, let body = message.body as? [String: Any], let cmd = body["cmd"] as? String else {
            return replyHandler(nil, "Malformed bridge message")
        }
        let args = Args(body)

        // Commands that touch UI run on the main thread.
        switch cmd {
        case "state": return replyHandler(app.stateForWeb(), nil)
        case "chooseRoot": return app.chooseRoot { replyHandler(["root": orNull($0?.path)], nil) }
        case "setTitle":
            app.setTitle(args.string("title") ?? "Excalidrive", edited: args.bool("edited"))
            return replyHandler(NSNull(), nil)
        case "setPref":
            if args.string("key") == "pngOnSave" { app.settings.pngOnSave = args.bool("value") }
            return replyHandler(NSNull(), nil)
        case "openExternal":
            if let s = args.string("url"), let url = URL(string: s), ["http", "https", "mailto"].contains(url.scheme) {
                NSWorkspace.shared.open(url)
            }
            return replyHandler(NSNull(), nil)
        case "reveal":
            if let url = try? app.store?.resolve(args.string("path") ?? "") {
                NSWorkspace.shared.activateFileViewerSelecting([url])
            }
            return replyHandler(NSNull(), nil)
        case "log":
            FileHandle.standardError.write(Data("[web] \(args.string("message") ?? "")\n".utf8))
            return replyHandler(NSNull(), nil)
        default: break
        }

        let store = app.store
        let settings = app.settings
        io.async {
            let result = Result<Any, Error> { try Self.run(cmd, args, store: store, settings: settings) }
            DispatchQueue.main.async {
                switch result {
                case .success(let value): replyHandler(value, nil)
                case .failure(let error): replyHandler(nil, error.localizedDescription)
                }
            }
        }
    }

    private static func run(_ cmd: String, _ args: Args, store: FileStore?, settings: Settings) throws -> Any {
        switch cmd {
        case "loadLibrary":
            let data = try? Data(contentsOf: Settings.libraryFile)
            return ["content": orNull(data.flatMap { String(data: $0, encoding: .utf8) })]
        case "saveLibrary":
            try Data(try args.require("content").utf8).write(to: Settings.libraryFile, options: .atomic)
            return NSNull()
        default: break
        }

        guard let store else { throw BridgeError("No folder selected") }
        switch cmd {
        case "list":
            let dir = args.string("dir") ?? ""
            let entries = try store.list(dir).map { e -> [String: Any] in
                ["name": e.name, "path": e.path, "kind": e.isDirectory ? "dir" : "file",
                 "mtime": e.modified.timeIntervalSince1970]
            }
            return ["dir": dir, "entries": entries]

        case "read":
            let path = try args.require("path")
            let (data, fp) = try store.read(path)
            guard let content = String(data: data, encoding: .utf8) else { throw BridgeError("File is not UTF-8 text") }
            settings.noteRecent(try store.resolve(path))
            return ["path": path, "content": content, "fingerprint": fp]

        case "fingerprint":
            return ["fingerprint": orNull(try store.fingerprint(try args.require("path")))]

        case "exists":
            return ["exists": try store.exists(try args.require("path"))]

        case "save":
            let path = try args.require("path")
            let outcome = try store.save(
                path, data: Data(try args.require("content").utf8), expected: args.string("fingerprint"),
                force: args.bool("force"), allowDataLoss: args.bool("allowDataLoss"))
            switch outcome {
            case .saved(let fp, let backup):
                settings.noteRecent(try store.resolve(path))
                // The diagram is safely saved at this point; a PNG failure is reported, not thrown.
                var png: Any = NSNull(), pngError: Any = NSNull()
                if let b64 = args.string("pngBase64") {
                    do {
                        guard let data = Data(base64Encoded: b64) else { throw BridgeError("Bad PNG data") }
                        png = try store.writePNG(besides: path, png: data)
                    } catch {
                        pngError = error.localizedDescription
                    }
                }
                return ["status": "saved", "fingerprint": fp, "backup": orNull(backup?.path),
                        "png": png, "pngError": pngError]
            case .conflict(let fp):
                return ["status": "conflict", "fingerprint": orNull(fp)]
            case .needsConfirmation(let problems):
                return ["status": "needsConfirmation", "problems": problems]
            }

        case "exportPng":
            guard let data = Data(base64Encoded: try args.require("base64")) else { throw BridgeError("Bad PNG data") }
            return ["png": try store.writePNG(besides: try args.require("path"), png: data)]

        default:
            throw BridgeError("Unknown command: \(cmd)")
        }
    }
}

struct BridgeError: LocalizedError {
    let errorDescription: String?
    init(_ message: String) { errorDescription = message }
}

/// Typed access to the JS message body.
struct Args {
    private let body: [String: Any]
    init(_ body: [String: Any]) { self.body = body }

    func string(_ key: String) -> String? { body[key] as? String }
    func bool(_ key: String) -> Bool { body[key] as? Bool ?? false }
    func require(_ key: String) throws -> String {
        guard let v = string(key) else { throw BridgeError("Missing argument: \(key)") }
        return v
    }
}

/// JS `null` for a missing value.
func orNull(_ value: Any?) -> Any { value ?? NSNull() }
