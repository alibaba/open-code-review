> Favor precision over recall: only report issues you are confident are real defects. If a finding depends on the host application’s Tera configuration, registered template names, or data trust boundary, report it only when the relevant information is available.

#### Tera Escaping Boundaries
- Untrusted values passed through `| safe` without prior context-appropriate sanitization
- HTML output from a template whose file path (or, for a template added without a file, its registered name) does not end in an autoescaped suffix: Tera's defaults are `.html`, `.htm`, and `.xml`, so a file-backed `page.html.tera` is not escaped unless the host adds suffixes such as `.html.tera` to `autoescape_on` (Rocket does)
- HTML-escaped values inserted into JavaScript, CSS, URL, or event-handler contexts as though HTML escaping protected those grammars
- `| json_encode | safe` inside a `<script>` element when the encoded data can contain `</script>` or other attacker-controlled markup
- Interpolated values in unquoted HTML attributes, where escaping alone does not establish an attribute boundary
- Do not report every `{{ value }}` as unescaped when the template path or host configuration shows autoescaping is on

#### Template Source and Host Functions
- User-controlled strings rendered as template source through the host application, such as `Tera::one_off` or `render_str`, rather than passed as context data
- `get_env` exposing secrets, tokens, or deployment configuration in rendered output
- Custom functions, filters, or tests registered by the host that perform I/O or reach sensitive objects, when called with template-controlled arguments
- Do not report functions specific to the host framework (for example Zola's `get_url` or `load_data`) unless the surrounding project shows that framework is in use

#### Undefined Values and Defaults
- Variables or attributes that may be absent from the context and are rendered without `is defined` or `| default(...)`: Tera fails the whole render on an undefined value, turning a missing field into an error page
- `| default(...)` expected to replace empty strings, `false`, or `0`, although it only applies when the value is undefined or `null`
- Truthiness checks used where valid falsy values such as `0`, `false`, or an empty string must stay distinct from missing data

#### Includes, Imports, Macros, and Inheritance
- Macros reading variables the caller assigned with `{% set %}`: a macro sees only its own arguments and the context supplied by the host application, not the calling template's local assignments
- Macro calls with misspelled keyword arguments or missing arguments that have no default
- Calls to macros in the same file without the `self::` namespace, or imported macro files used without `{% import ... as name %}`
- `{% extends %}` preceded by anything other than comments and `{% import %}` tags, or content outside `{% block %}` in a child template that is expected to render
- Child templates overriding a block but omitting `{{ super() }}` when the parent block contains required structure or security metadata
- `{% include %}` exposing sensitive context, since included templates receive the including template's context

#### Scope and Output Correctness
- `{% set %}` inside a `for` loop expected to change a variable outside the loop; Tera scopes such assignments to the loop, and `{% set_global %}` is required. A `{% set %}` inside a plain `{% block %}` does change the outer variable
- Loop metadata such as `loop.index` (1-based) and `loop.index0` mixed in the same identifier or pagination calculation
- Whitespace-control markers (`{%-`, `-%}`, `{{-`, `-}}`) that join tokens, lines, attributes, or generated source unexpectedly
- Conditions that emit only one half of a required delimiter, tag, quote, or structured-output field
- `{% raw %}` blocks that unintentionally wrap template logic, or template syntax meant to be literal output left outside `{% raw %}`

#### Performance
- Custom host functions that hit a database, filesystem, or network called repeatedly inside a loop when the result could be prepared once by the application
- Repeated sorting, grouping, filtering, or serialization of the same collection within one render
