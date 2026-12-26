// swift-tools-version:5.10
import PackageDescription

let package = Package(
    name: "Excalidrive",
    platforms: [.macOS(.v13)],
    targets: [
        // File access rules (path confinement, conflict detection, safe saves). No UI.
        .target(name: "ExcalidriveCore"),
        // The AppKit/WebKit shell.
        .executableTarget(name: "Excalidrive", dependencies: ["ExcalidriveCore"]),
        .testTarget(name: "ExcalidriveCoreTests", dependencies: ["ExcalidriveCore"]),
    ]
)
