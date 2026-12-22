# SofaNotes

[SofaNotes website](https://laurentplagne.github.io/SofaNotes/) · [Lire en français](README.fr.md)

**Review from the sofa.** Start SofaNotes on your computer, then scan its QR code to open a PDF, an HTML page, or a source file on your phone. Select a passage, type or dictate a comment, and pick up the structured Markdown notes on your computer. Share them with a colleague or hand them to a coding agent.

![A laptop shows a QR code. A reader on a sofa uses a phone to dictate a comment on a passage. An arrow takes the structured comments back to the laptop.](docs/review-from-the-sofa.webp)

## Quick start

1. Download and unpack the archive for your system from [GitHub Releases](https://github.com/LaurentPlagne/SofaNotes/releases). For an Apple Silicon Mac, choose `sofa-notes-darwin-arm64.tar.gz`. The archive contains a standalone executable. If there is no release for your system, [build from source](#build-from-source).
2. In a terminal, open the extracted folder and run SofaNotes with the file or folder you want to review.

   ```sh
   # macOS and Linux
   ./sofa-notes "$HOME/Documents/My report.pdf"
   ./sofa-notes "$HOME/path/to/my-project"
   ```

   ```powershell
   # Windows (PowerShell)
   .\sofa-notes.exe "$HOME\Documents\My report.pdf"
   ```

3. Connect your phone or tablet to the same network and scan the QR code in the terminal. You can also enter the address printed next to it.
4. Tap **💬**, then type a comment or dictate it with your keyboard's microphone. The computer saves it in **`Comments.md`**, next to the file or at the root of the shared folder.

On a Mac, type `./sofa-notes ` in Terminal and drag the file from Finder into the terminal window to insert its path. Press **Ctrl+C** to stop sharing.

## Review and annotate

| Content | How to anchor a comment |
| --- | --- |
| PDF | Tap 💬 to comment on a page, or select a passage first. **Texte** reflows the text for your screen, while **PDF** preserves the page layout. You can annotate a scanned PDF by page. |
| Source code and Markdown | Tap a line number, then tap another to select a range. **A+** enlarges the text, and **retour ligne** wraps long lines. |
| HTML | Select a passage before tapping 💬. For a page that uses local images or stylesheets, share the folder that contains them. |

In the 💬 panel, **Tous les commentaires** opens the review page. PDF links take you back to the page and its highlighted passage. When you share a single file, the review page and **Tout effacer** apply to that file.

`Comments.md` collects the folder's comments with the file path, line range or page number, and the quoted passage where applicable. Attach it to a request for revisions.

SofaNotes keeps the editable annotations in `.commentaires.json`. Reopen a file or folder from an earlier version to regenerate `Comments.md` from that data. An existing `COMMENTAIRES.md` remains available as an earlier export. If the folder already contains a document named `Comments.md`, SofaNotes uses a free numbered name such as `Comments (2).md` for the new export and prints its path in the terminal.

## Options and connectivity

- With no path, SofaNotes shares the current directory. A directory opens its `index.html` if present, or shows a file list.
- If port 8000 is in use, put `-port 8080` before the path, as in `./sofa-notes -port 8080 report.pdf`. Use `-noqr` to hide the QR code or `-h` for help.
- If your phone cannot connect, check that both devices are on the same network and that the computer's firewall allows incoming connections. Start by trying `http://localhost:8000/` on the computer running SofaNotes.
- If macOS blocks the downloaded executable, you can build it on your Mac. The release binaries are distributed without Apple notarization. [About opening apps on macOS](https://support.apple.com/en-us/102445)
- SofaNotes serves files over HTTP without accounts. Anyone who can reach the address can view the share and modify comments. Use it on a trusted network and share only the files you want to review.

## Build from source

Building requires Go 1.24.7 or later. Run the commands from the project directory.

```sh
go build -o sofa-notes .
go test ./...
./sofa-notes "/path/to/report.pdf"
```

On Windows, use `go build -o sofa-notes.exe .`. The executable embeds the interface and [PDF.js 6.5.438](https://github.com/mozilla/pdf.js/releases/tag/v6.5.438). The host computer serves the files and comments, and the PDF viewer works offline.

The server and its tests are at the root of the repository. [`web/`](web/) contains the interface, the PDF viewer, and the PDF.js assets and licenses. The [packaging script](scripts/package.sh) builds archives for macOS, Linux, and Windows with their third-party notices.

The [GitHub workflow](.github/workflows/build.yml) runs checks on all three systems. When a version tag such as `v0.1.0` is pushed, the workflow attaches the five `sofa-notes-*` archives to a draft release.

## License

SofaNotes is licensed under the [MIT License](LICENSE). PDF.js and its assets retain their [third-party licenses](web/pdfjs/).
