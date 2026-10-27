; Markdown in the instructions of memos: the content of entries whose
; name ends in /instructions. Its lines are child nodes, so they have to
; be included.
((file_entry
   (file_marker (filename) @_name)
   (file_content) @injection.content)
 (#match? @_name "/instructions$")
 (#set! injection.language "markdown")
 (#set! injection.include-children))
