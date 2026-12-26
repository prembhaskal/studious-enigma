import XCTest
@testable import ExcalidriveCore

final class ConfigTests: XCTestCase {
    func testParsesRootWithTildeQuotesAndComments() {
        let text = """
        # comment
        OTHER=1

          root = "~/Google Drive/My Drive/excalidraw"
        """
        XCTAssertEqual(Config.parse(text, home: "/Users/me").root?.path, "/Users/me/Google Drive/My Drive/excalidraw")
        XCTAssertEqual(Config.parse("ROOT='/abs/path'", home: "/h").root?.path, "/abs/path")
        XCTAssertEqual(Config.parse("ROOT=~", home: "/h").root?.path, "/h")
    }

    func testMissingOrEmptyRoot() {
        XCTAssertNil(Config.parse("", home: "/h").root)
        XCTAssertNil(Config.parse("ROOT=", home: "/h").root)
        XCTAssertNil(Config.parse("# ROOT=/x", home: "/h").root)
        XCTAssertNil(Config.load(from: URL(fileURLWithPath: "/nonexistent/config")).root)
    }
}
