import AppKit
@preconcurrency import WebKit

/// End-to-end test hook (scripts/e2e.sh): with EXCALIDRIVE_SELFTEST=<file.js>, run that
/// async JS body inside the real app once the UI is up, print the outcome, and exit
/// with 0 (returned "ok") or 1. EXCALIDRIVE_SNAPSHOT=<png> also saves a screenshot.
enum SelfTest {
    static func run(scriptPath: String, webView: WKWebView) {
        guard let script = try? String(contentsOfFile: scriptPath, encoding: .utf8) else {
            return finish("cannot read \(scriptPath)", ok: false)
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
            webView.callAsyncJavaScript(script, in: nil, in: .page) { result in
                let outcome: (String, Bool)
                switch result {
                case .success(let value): outcome = ("\(value)", value as? String == "ok")
                case .failure(let error): outcome = ("\(error)", false)
                }
                guard let shot = ProcessInfo.processInfo.environment["EXCALIDRIVE_SNAPSHOT"] else {
                    return finish(outcome.0, ok: outcome.1)
                }
                webView.takeSnapshot(with: nil) { image, _ in
                    if let tiff = image?.tiffRepresentation, let rep = NSBitmapImageRep(data: tiff),
                       let png = rep.representation(using: .png, properties: [:]) {
                        try? png.write(to: URL(fileURLWithPath: shot))
                    }
                    finish(outcome.0, ok: outcome.1)
                }
            }
        }
    }

    private static func finish(_ message: String, ok: Bool) {
        print("SELFTEST \(ok ? "PASS" : "FAIL"): \(message)")
        fflush(stdout)
        exit(ok ? 0 : 1)
    }
}
