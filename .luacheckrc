std = "ngx_lua"
max_line_length = 130
max_cyclomatic_complexity = 10

files["plugins/*/spec"] = { std = "+busted", globals = { "ngx", "helpers" }, max_line_length = 160 }
