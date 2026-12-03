; The lines of file_content are child nodes, which include-children keeps
; in the injection.
((file_entry
   (file_marker (filename) @_name)
   (file_content) @injection.content)
 (#match? @_name "/instructions$")
 (#set! injection.language "markdown")
 (#set! injection.include-children))
