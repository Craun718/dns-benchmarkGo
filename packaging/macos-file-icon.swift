import AppKit

let arguments = CommandLine.arguments
guard arguments.count == 3, let icon = NSImage(contentsOfFile: arguments[1]) else {
    fatalError("usage: macos-file-icon.swift icon.png executable")
}
guard NSWorkspace.shared.setIcon(icon, forFile: arguments[2]) else {
    fatalError("could not set the Finder icon for \(arguments[2])")
}
