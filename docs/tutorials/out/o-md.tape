Output o-md.mp4

Set Shell "bash"
Set Width 1280
Set Height 720
Set FontSize 16
Set Padding 16
Set TypingSpeed 50ms
Set Theme "TokyoNight"

Hide
Type "o-md docs/tutorials/fixtures"
Enter
Sleep 1500ms
Show

# Section: Browse, Filter, and Sort Documents
# Launch o-md on a Markdown workspace to see titles, folders, open tasks, and review notes alongside the reader.
Sleep 1400ms

# Press / and type a query to filter documents live across titles, folders, and paths.
Type "/"
Type "Deploy"
Sleep 1300ms

# Press Esc to clear the live filter and restore every document in the workspace.
Escape
Sleep 1000ms

# Press s to sort the workspace alphabetically by document title.
Type "s"
Sleep 1100ms

# Press g b to group documents by folder so nested guides stand out clearly.
Type "g"
Type "b"
Sleep 1300ms

# Cycle grouping back to a flat list before opening a document.
Type "g"
Type "b"
Type "g"
Type "b"
Sleep 800ms

# Section: Read Documents and Navigate the Table of Contents
# Press g g then j to select Architecture Overview and preview it in the reader pane.
Type "g"
Type "g"
Type "j"
Sleep 1000ms

# Press Enter to focus the Markdown reader pane.
Enter
Sleep 1200ms

# Press t to open the headings Table of Contents beside the document.
Type "t"
Sleep 1400ms

# Step through the Table of Contents with Ctrl+N and press g o to jump directly to Quickstart Commands.
Ctrl+N
Ctrl+N
Type "g"
Type "o"
Sleep 1400ms

# Press ] to jump straight to the next heading, Open Action Items.
Type "]"
Sleep 1200ms

# Press [ to jump back up to the previous heading.
Type "["
Sleep 1100ms

# Press t again to close the Table of Contents and reclaim full reader width.
Type "t"
Sleep 800ms

# Section: Follow Links Between Markdown Documents
# Press n in the reader to advance the active link badge to the next Markdown link.
Type "n"
Sleep 1200ms

# Press N to step back to the Deployment Runbook link.
Type "N"
Sleep 1100ms

# Press Enter to follow the active Markdown link directly into Deployment Runbook.
Enter
Sleep 1400ms

# Press Enter on the return link in Deployment Runbook to navigate back to Architecture Overview.
Enter
Sleep 1300ms

# Press Tab to toggle focus back from the reader to the document list.
Tab
Sleep 1000ms

# Section: Yank Code Blocks and Inspect Document Metadata
# Press y to yank the nearest fenced code block from the focused document.
Type "y"
Sleep 1200ms

# Press Y to copy the active document's file path to the register.
Type "Y"
Sleep 1100ms

# Cycle sort with s until documents are ranked by open checklist tasks.
Type "s"
Type "s"
Type "s"
Sleep 1100ms

# Press S to reverse the sort so documents with the most open tasks rise to the top.
Type "S"
Sleep 1300ms

# Section: Create, Rename, and Archive Notes Safely
# Press a to open the New document form and enter a filename.
Type "a"
Type "sprint-notes"
Sleep 1200ms

# Press Enter to submit the form and create sprint-notes.md in the workspace.
Enter
Sleep 1300ms

# Press r to rename the focused document safely while preserving its document identity.
Type "r"
Ctrl+U
Type "retro-notes"
Enter
Sleep 1300ms

# Press D to archive the document under .archive and hide it from the active list.
Type "D"
Sleep 1300ms

# Press . to toggle archived visibility and inspect archived files marked with ▣.
Type "."
Sleep 1300ms

# Press . again to return to active documents only.
Type "."
Sleep 800ms

# Section: Explore Commands with the Palette and Live Help
# Press : to open the command palette and filter available actions by keyword.
Type ":"
Type "toc"
Sleep 1400ms

# Press Esc to close the command palette.
Escape
Sleep 700ms

# Press ? to open live help showing every active key binding for the list, reader, and modals.
Type "?"
Sleep 1600ms

