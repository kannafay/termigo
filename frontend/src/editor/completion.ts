// Cache only static language data. File identifiers belong to one request.
export type Hint = {
  label: string
  kind: 'Keyword' | 'Function' | 'Method' | 'Property' | 'Snippet' | 'Module' | 'Text'
  snippet?: string
  detail?: string
}

type Grammar = {
  keywords?: string[]
  typeKeywords?: string[]
  phpKeywords?: string[]
  builtins?: string[]
  builtinFunctions?: string[]
}

// The bundled Monaco definitions expose the same lazy module used for
// highlighting. Custom languages like JSON may have no Monarch loader.
type Definition = { id: string; loader?: () => Promise<{ language?: Grammar }> }

const web = {
  console: 'log warn error info debug table time timeEnd trace dir clear group groupEnd',
  JSON: 'parse stringify',
  Math: 'abs ceil floor max min pow random round sqrt trunc sign clamp',
  Object: 'assign create entries fromEntries freeze keys values hasOwn defineProperty',
  Array: 'from isArray of',
  Promise: 'all allSettled any race reject resolve withResolvers',
  Number: 'isFinite isInteger isNaN parseFloat parseInt',
  String: 'fromCharCode fromCodePoint raw',
  Date: 'now parse UTC',
  URL: 'canParse createObjectURL parse revokeObjectURL',
  Intl: 'DateTimeFormat NumberFormat Collator RelativeTimeFormat',
  Reflect: 'apply construct deleteProperty get has ownKeys set',
  document:
    'createElement createTextNode createDocumentFragment getElementById getElementsByClassName getElementsByTagName querySelector querySelectorAll addEventListener removeEventListener body head title cookie',
  window:
    'addEventListener removeEventListener setTimeout setInterval clearTimeout clearInterval requestAnimationFrame cancelAnimationFrame fetch location history localStorage sessionStorage navigator matchMedia getComputedStyle open postMessage',
  navigator: 'clipboard userAgent language languages onLine sendBeacon share',
  localStorage: 'getItem setItem removeItem clear key length',
  sessionStorage: 'getItem setItem removeItem clear key length',
}

const members: Record<string, Record<string, string>> = {
  javascript: web,
  typescript: web,
  go: {
    fmt: 'Errorf Fprint Fprintf Fprintln Print Printf Println Scan Scanf Scanln Sprint Sprintf Sprintln',
    strings:
      'Builder Clone Compare Contains ContainsAny Cut CutPrefix CutSuffix EqualFold Fields HasPrefix HasSuffix Index Join LastIndex Map Repeat Replace ReplaceAll Split SplitN ToLower ToUpper Trim TrimLeft TrimPrefix TrimRight TrimSpace TrimSuffix',
    bytes: 'Buffer Compare Contains Cut Equal Fields HasPrefix HasSuffix Index Join NewBuffer NewReader ReplaceAll Split TrimSpace',
    strconv: 'Atoi AppendInt FormatBool FormatFloat FormatInt Itoa ParseBool ParseFloat ParseInt Quote Unquote',
    json: 'Marshal MarshalIndent Unmarshal NewDecoder NewEncoder Valid',
    time: 'After Date Duration Format Millisecond Minute Now Parse ParseDuration Second Since Sleep Ticker Timer Until',
    os: 'Args Chdir Chmod Create CreateTemp Environ Exit Getenv Getwd LookupEnv Mkdir MkdirAll Open OpenFile ReadDir ReadFile Remove RemoveAll Rename Stat Stderr Stdin Stdout TempDir WriteFile',
    io: 'Copy CopyN Discard EOF LimitReader MultiReader MultiWriter NopCloser Pipe ReadAll ReadFull WriteString',
    filepath: 'Abs Base Clean Dir Ext Glob Join Match Rel Split Walk WalkDir',
    context: 'Background CancelFunc TODO WithCancel WithCancelCause WithDeadline WithTimeout WithValue WithoutCancel',
    http: 'Client Cookie DefaultClient Error FileServer Get Handle HandleFunc Handler HandlerFunc ListenAndServe MethodGet MethodPost NewRequest NewRequestWithContext NewServeMux Post Redirect Request Response ResponseWriter ServeMux Server StatusBadRequest StatusCreated StatusForbidden StatusInternalServerError StatusNotFound StatusOK StatusUnauthorized',
    sync: 'Cond Map Mutex Once OnceFunc Pool RWMutex WaitGroup',
    errors: 'As Is Join New Unwrap',
    log: 'Fatal Fatalf Fatalln Flags New Panic Panicf Print Printf Println SetFlags SetOutput',
    slog: 'Any Bool Debug DebugContext Default Duration Error ErrorContext Group Info InfoContext Int Int64 New NewJSONHandler NewTextHandler SetDefault String Warn WarnContext With',
    regexp: 'Compile MustCompile QuoteMeta',
    slices: 'BinarySearch Clone Compact Compare Concat Contains Delete Equal Grow Index Insert Max Min Reverse Sort SortFunc',
    maps: 'Clone Copy DeleteFunc Equal Keys Values',
  },
  python: {
    os: 'chdir environ getcwd getenv listdir makedirs mkdir path remove rename rmdir scandir stat system walk',
    sys: 'argv builtin_module_names executable exit getsizeof modules path platform stderr stdin stdout version',
    json: 'dump dumps load loads',
    math: 'ceil cos e fabs floor gcd inf isclose isfinite isinf isnan log log10 log2 pi pow sin sqrt tan trunc',
    re: 'compile escape findall finditer fullmatch match search split sub subn IGNORECASE MULTILINE DOTALL',
    datetime: 'date datetime time timedelta timezone',
    time: 'monotonic perf_counter sleep strftime strptime time',
    subprocess: 'CalledProcessError CompletedProcess PIPE Popen STDOUT check_call check_output run',
    logging: 'CRITICAL DEBUG ERROR INFO WARNING basicConfig debug error exception getLogger info warning',
    pathlib: 'Path PosixPath PurePath WindowsPath',
    shutil: 'copy copy2 copytree disk_usage move rmtree unpack_archive which',
    asyncio: 'create_task gather get_running_loop Queue run sleep wait_for',
    collections: 'Counter OrderedDict defaultdict deque namedtuple',
    itertools: 'accumulate chain combinations cycle dropwhile groupby islice permutations product repeat takewhile',
    functools: 'cache cmp_to_key lru_cache partial reduce wraps',
  },
  php: {
    PDO: 'ATTR_DEFAULT_FETCH_MODE ATTR_ERRMODE ERRMODE_EXCEPTION FETCH_ASSOC FETCH_OBJ PARAM_INT PARAM_STR',
    DateTime: 'ATOM COOKIE ISO8601 RFC3339 createFromFormat',
  },
}

const functions: Record<string, string> = {
  javascript:
    'fetch setTimeout setInterval clearTimeout clearInterval requestAnimationFrame parseInt parseFloat isNaN isFinite encodeURIComponent decodeURIComponent structuredClone queueMicrotask atob btoa',
  typescript:
    'fetch setTimeout setInterval clearTimeout clearInterval requestAnimationFrame parseInt parseFloat isNaN isFinite encodeURIComponent decodeURIComponent structuredClone queueMicrotask atob btoa',
  go: 'append cap clear close complex copy delete imag len make max min new panic print println real recover',
  python:
    'abs all any ascii bin bool breakpoint bytearray bytes callable chr classmethod compile complex delattr dict dir divmod enumerate eval exec filter float format frozenset getattr globals hasattr hash help hex id input int isinstance issubclass iter len list locals map max memoryview min next object oct open ord pow print property range repr reversed round set setattr slice sorted staticmethod str sum super tuple type vars zip',
  php: 'array_column array_combine array_diff array_filter array_flip array_intersect array_key_exists array_keys array_map array_merge array_pad array_pop array_push array_reduce array_reverse array_search array_shift array_slice array_unique array_unshift array_values base64_decode base64_encode count date define defined die dirname empty exit explode file_exists file_get_contents file_put_contents filter_var gettype hash header htmlspecialchars http_response_code implode in_array intval is_array is_bool is_dir is_file is_int is_null is_numeric is_object is_string isset json_decode json_encode json_last_error ksort ltrim mb_strlen mb_substr md5 microtime mkdir nl2br number_format parse_url password_hash password_verify pathinfo preg_match preg_match_all preg_replace print_r printf range rawurlencode rtrim scandir serialize session_start sha1 sort sprintf str_contains str_ends_with str_pad str_repeat str_replace str_split str_starts_with stripos strlen strpos strtolower strtoupper strtotime substr time trim ucfirst unlink unserialize urlencode usort var_dump var_export',
  rust: 'Some None Ok Err Box Vec String format println eprintln vec matches panic todo unimplemented assert assert_eq dbg',
  lua: 'assert error ipairs next pairs pcall print rawget rawset require select setmetatable tonumber tostring type xpcall',
  sql: 'COUNT SUM AVG MIN MAX COALESCE IFNULL NULLIF CONCAT CONCAT_WS LOWER UPPER TRIM SUBSTRING LENGTH REPLACE CAST CONVERT NOW CURRENT_TIMESTAMP CURDATE DATE_FORMAT DATEDIFF ROUND FLOOR CEIL ABS ROW_NUMBER RANK DENSE_RANK OVER PARTITION',
  shell:
    'awk basename cat cd chmod chown cp curl cut date df dirname docker du echo env eval exec exit export find free git grep head id journalctl jq kill less ln local ls mkdir mv nginx printf ps pwd read readonly rm rsync scp sed set shift sleep sort source ss stat sudo systemctl tail tar tee test touch tr trap uname uniq unset uptime wc wget which xargs',
  powershell:
    'Clear-Host Copy-Item ForEach-Object Format-Table Get-ChildItem Get-Command Get-Content Get-Date Get-Item Get-Location Get-NetAdapter Get-Process Get-Service Get-Volume Invoke-RestMethod Invoke-WebRequest Join-Path Measure-Object Move-Item New-Item Out-File Remove-Item Rename-Item Restart-Service Select-Object Select-String Set-Content Set-Location Sort-Object Split-Path Start-Process Start-Service Stop-Process Stop-Service Test-Connection Test-Path Where-Object Write-Error Write-Host Write-Output Write-Warning',
}

const cssValues: Record<string, string> = {
  display: 'block flex grid inline inline-block inline-flex inline-grid none contents flow-root table table-cell',
  position: 'absolute fixed relative static sticky',
  overflow: 'auto hidden scroll visible clip',
  'overflow-x': 'auto hidden scroll visible clip',
  'overflow-y': 'auto hidden scroll visible clip',
  'align-items': 'center stretch flex-start flex-end baseline start end',
  'align-self': 'auto center stretch flex-start flex-end baseline',
  'align-content': 'center stretch flex-start flex-end space-between space-around space-evenly',
  'justify-content': 'center space-between space-evenly space-around flex-start flex-end start end',
  'justify-items': 'center stretch start end',
  'place-items': 'center stretch start end',
  'place-content': 'center stretch start end space-between space-around',
  'flex-direction': 'column column-reverse row row-reverse',
  'flex-wrap': 'nowrap wrap wrap-reverse',
  'box-sizing': 'border-box content-box',
  cursor: 'auto default pointer text move grab grabbing not-allowed wait progress crosshair col-resize row-resize nwse-resize nesw-resize ew-resize ns-resize',
  'text-align': 'left center right justify start end',
  'text-decoration': 'none underline line-through overline',
  'text-transform': 'none uppercase lowercase capitalize',
  'text-overflow': 'clip ellipsis',
  'white-space': 'normal nowrap pre pre-wrap pre-line break-spaces',
  'word-break': 'normal break-all keep-all break-word',
  'overflow-wrap': 'normal break-word anywhere',
  'font-weight': 'normal bold 100 200 300 400 500 600 700 800 900',
  'font-style': 'normal italic oblique',
  visibility: 'visible hidden collapse',
  'pointer-events': 'auto none all',
  'user-select': 'auto none text all contain',
  'object-fit': 'contain cover fill none scale-down',
  'background-size': 'auto cover contain',
  'background-repeat': 'repeat no-repeat repeat-x repeat-y round space',
  'background-position': 'center top bottom left right',
  'border-style': 'none solid dashed dotted double groove ridge inset outset',
  resize: 'none both horizontal vertical',
  'scroll-behavior': 'auto smooth',
  isolation: 'auto isolate',
  'color-scheme': 'light dark normal',
  'list-style': 'none disc circle square decimal',
  appearance: 'none auto',
}

const properties = [
  ...new Set([
    ...Object.keys(cssValues),
    ...'accent-color animation animation-delay animation-duration animation-fill-mode animation-iteration-count animation-name animation-timing-function aspect-ratio backdrop-filter background background-clip background-color background-image border border-bottom border-color border-left border-radius border-right border-top border-width bottom box-shadow caret-color clip-path color column-gap columns content counter-increment counter-reset fill filter flex flex-basis flex-grow flex-shrink font font-family font-feature-settings font-size font-variant-numeric gap grid grid-area grid-auto-columns grid-auto-flow grid-auto-rows grid-column grid-row grid-template-areas grid-template-columns grid-template-rows height inset inset-block inset-inline left letter-spacing line-height margin margin-block margin-bottom margin-inline margin-left margin-right margin-top mask max-height max-width min-height min-width mix-blend-mode object-position opacity order outline outline-color outline-offset outline-style outline-width overscroll-behavior padding padding-block padding-bottom padding-inline padding-left padding-right padding-top perspective right rotate row-gap scale scroll-margin scroll-padding scroll-snap-align scroll-snap-type stroke stroke-width tab-size text-indent text-shadow text-underline-offset top transform transform-origin transition transition-delay transition-duration transition-property transition-timing-function translate vertical-align width will-change z-index'.split(
      ' ',
    ),
  ]),
]

const tags =
  'a article aside audio body button canvas code details dialog div dl dt dd fieldset figure figcaption footer form h1 h2 h3 h4 h5 h6 head header html iframe label legend li link main mark meta nav noscript ol option p picture pre progress script section select small span strong style summary svg table tbody td template textarea tfoot th thead time title tr ul video img input br hr'.split(
    ' ',
  )
const voidTags = new Set(['area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta', 'param', 'source', 'track', 'wbr'])

const keywords: Record<string, string> = {
  dockerfile:
    'FROM WORKDIR COPY ADD RUN CMD ENV ARG ENTRYPOINT EXPOSE HEALTHCHECK LABEL SHELL STOPSIGNAL USER VOLUME ONBUILD AS',
  json: 'true false null',
  ini: 'true false yes no on off server location listen server_name root index try_files proxy_pass proxy_set_header proxy_http_version proxy_read_timeout proxy_connect_timeout upstream ssl_certificate ssl_certificate_key ssl_protocols gzip gzip_types client_max_body_size access_log error_log add_header return rewrite include worker_processes worker_connections keepalive_timeout Description After Wants Requires Type User Group WorkingDirectory ExecStart ExecReload ExecStop Restart RestartSec Environment EnvironmentFile WantedBy LimitNOFILE',
  yaml: 'true false null version services volumes networks image build container_name ports environment env_file depends_on restart command entrypoint working_dir healthcheck logging deploy apiVersion kind metadata spec containers replicas selector template name namespace labels annotations on jobs runs-on steps uses run with env',
  sql: 'SELECT DISTINCT FROM WHERE AND OR NOT IN IS NULL LIKE BETWEEN EXISTS JOIN INNER LEFT RIGHT FULL OUTER CROSS ON GROUP BY HAVING ORDER ASC DESC LIMIT OFFSET INSERT INTO VALUES UPDATE SET DELETE CREATE ALTER DROP TABLE INDEX VIEW DATABASE TRIGGER PROCEDURE FUNCTION PRIMARY KEY FOREIGN REFERENCES UNIQUE DEFAULT CHECK CONSTRAINT AUTO_INCREMENT ENGINE CHARSET UNION ALL CASE WHEN THEN ELSE END AS',
  php: '$_GET $_POST $_REQUEST $_SERVER $_SESSION $_COOKIE $_FILES $_ENV $this self parent static true false null',
}

const scripts: Record<string, { snippet: string; detail: string }> = {
  log: { snippet: 'console.log(${1:value})$0', detail: 'console.log(...)' },
  forof: { snippet: 'for (const ${1:item} of ${2:items}) {\n\t$0\n}', detail: 'for...of 循环' },
  fn: { snippet: 'function ${1:name}(${2}) {\n\t$0\n}', detail: '函数声明' },
  asyncfn: { snippet: 'async function ${1:name}(${2}) {\n\t$0\n}', detail: '异步函数' },
  trycatch: { snippet: 'try {\n\t$1\n} catch (${2:err}) {\n\t$0\n}', detail: 'try...catch 块' },
  afn: { snippet: 'const ${1:name} = (${2}) => {\n\t$0\n}', detail: '箭头函数' },
}

const templates: Record<string, Record<string, { snippet: string; detail?: string }>> = {
  go: {
    func: { snippet: 'func ${1:name}(${2}) {\n\t$0\n}', detail: '函数定义' },
    method: { snippet: 'func (${1:r} *${2:Receiver}) ${3:Name}(${4}) ${5:error} {\n\t$0\n}', detail: '方法定义' },
    main: { snippet: 'func main() {\n\t$0\n}', detail: 'main 入口函数' },
    iferr: { snippet: 'if err != nil {\n\t${1:return err}\n}$0', detail: '错误判断' },
    forrange: { snippet: 'for ${1:i}, ${2:item} := range ${3:items} {\n\t$0\n}', detail: 'for range 遍历' },
    struct: { snippet: 'type ${1:Name} struct {\n\t$0\n}', detail: '结构体定义' },
    interface: { snippet: 'type ${1:Name} interface {\n\t$0\n}', detail: '接口定义' },
    test: { snippet: 'func Test${1:Name}(t *testing.T) {\n\t$0\n}', detail: '单元测试函数' },
  },
  javascript: scripts,
  typescript: {
    ...scripts,
    iface: { snippet: 'interface ${1:Name} {\n\t$0\n}', detail: 'TypeScript 接口' },
    type: { snippet: 'type ${1:Name} = $0', detail: '类型别名' },
  },
  python: {
    def: { snippet: 'def ${1:name}(${2}):\n\t$0', detail: '函数定义' },
    asyncdef: { snippet: 'async def ${1:name}(${2}):\n\t$0', detail: '异步函数' },
    class: { snippet: 'class ${1:Name}:\n\tdef __init__(self${2}):\n\t\t$0', detail: '类定义' },
    forin: { snippet: 'for ${1:item} in ${2:items}:\n\t$0', detail: 'for 循环' },
    with: { snippet: 'with ${1:open(path)} as ${2:f}:\n\t$0', detail: '上下文管理器' },
    try: { snippet: 'try:\n\t$1\nexcept ${2:Exception} as ${3:e}:\n\t$0', detail: '异常处理' },
    main: { snippet: 'if __name__ == "__main__":\n\t$0', detail: '主入口守卫' },
  },
  shell: {
    shebang: { snippet: '#!/usr/bin/env bash\nset -euo pipefail\n\n$0', detail: 'Bash 严格模式头' },
    if: { snippet: 'if [ ${1:condition} ]; then\n\t$0\nfi', detail: 'if 条件' },
    ifelse: { snippet: 'if [ ${1:condition} ]; then\n\t$2\nelse\n\t$0\nfi', detail: 'if/else 条件' },
    for: { snippet: 'for ${1:item} in ${2:items}; do\n\t$0\ndone', detail: 'for 循环' },
    while: { snippet: 'while ${1:condition}; do\n\t$0\ndone', detail: 'while 循环' },
    case: { snippet: 'case "${1:$var}" in\n\t${2:pattern})\n\t\t$0\n\t\t;;\nesac', detail: 'case 分支' },
    fn: { snippet: '${1:name}() {\n\t$0\n}', detail: 'Shell 函数' },
  },
  php: {
    php: { snippet: '<?php\n$0', detail: 'PHP 标签' },
    fn: { snippet: 'function ${1:name}(${2}) {\n\t$0\n}', detail: '函数定义' },
    class: { snippet: 'class ${1:Name}\n{\n\t$0\n}', detail: '类定义' },
    foreach: { snippet: 'foreach ($${1:items} as $${2:item}) {\n\t$0\n}', detail: 'foreach 循环' },
    try: { snippet: 'try {\n\t$1\n} catch (\\Throwable $${2:e}) {\n\t$0\n}', detail: 'try...catch' },
  },
  rust: {
    fn: { snippet: 'fn ${1:name}(${2}) {\n\t$0\n}', detail: '函数定义' },
    struct: { snippet: 'struct ${1:Name} {\n\t$0\n}', detail: '结构体' },
    impl: { snippet: 'impl ${1:Name} {\n\t$0\n}', detail: 'impl 块' },
    match: { snippet: 'match ${1:value} {\n\t${2:_} => $0,\n}', detail: 'match 匹配' },
  },
  sql: {
    selectfrom: { snippet: 'SELECT ${1:*} FROM ${2:table_name}$0', detail: 'SELECT 查询' },
    insertinto: { snippet: 'INSERT INTO ${1:table_name} (${2:columns}) VALUES (${3:values});$0', detail: 'INSERT 语句' },
    updateset: { snippet: 'UPDATE ${1:table_name} SET ${2:col} = ${3:val} WHERE ${4:condition};$0', detail: 'UPDATE 语句' },
    deletefrom: { snippet: 'DELETE FROM ${1:table_name} WHERE ${2:condition};$0', detail: 'DELETE 语句' },
    createtable: {
      snippet: 'CREATE TABLE ${1:table_name} (\n\tid BIGINT PRIMARY KEY AUTO_INCREMENT,\n\t$0\n);',
      detail: 'CREATE TABLE 建表',
    },
  },
  ini: {
    'nginx-server': {
      snippet: 'server {\n\tlisten ${1:80};\n\tserver_name ${2:example.com};\n\n\tlocation / {\n\t\t$0\n\t}\n}',
      detail: 'Nginx server 块',
    },
    'nginx-proxy': {
      snippet:
        'location ${1:/} {\n\tproxy_pass http://${2:127.0.0.1:8080};\n\tproxy_set_header Host \\$host;\n\tproxy_set_header X-Real-IP \\$remote_addr;\n\tproxy_set_header X-Forwarded-For \\$proxy_add_x_forwarded_for;\n\t$0\n}',
      detail: 'Nginx 反向代理',
    },
    'systemd-service': {
      snippet:
        '[Unit]\nDescription=${1:Service Name}\nAfter=network.target\n\n[Service]\nType=simple\nExecStart=${2:/usr/local/bin/app}\nRestart=on-failure\n\n[Install]\nWantedBy=multi-user.target\n$0',
      detail: 'Systemd 服务单元',
    },
  },
  dockerfile: {
    multistage: {
      snippet:
        'FROM ${1:node:22-alpine} AS builder\nWORKDIR /app\nCOPY . .\nRUN ${2:npm ci && npm run build}\n\nFROM ${3:nginx:alpine}\nCOPY --from=builder /app/dist /usr/share/nginx/html\nEXPOSE ${4:80}\n$0',
      detail: '多阶段构建模板',
    },
  },
}

function words(list: string | undefined, kind: Hint['kind']): Hint[] {
  return list ? list.split(' ').map((label) => ({ label, kind })) : []
}

export function languageSnippets(id: string): Hint[] {
  return Object.entries(templates[id] ?? {}).map(([label, item]) => ({
    label,
    kind: 'Snippet',
    snippet: item.snippet,
    detail: item.detail,
  }))
}

// Merge only the text supplied by the active model. Avoid duplicate keywords
// and never keep document identifiers in the shared vocabulary.
function withIdentifiers(hints: Hint[], text: string, word: string, owner?: string): Hint[] {
  const seen = new Set(hints.map((hint) => hint.label))
  const result = [...hints]
  for (const match of text.matchAll(/[$_\p{L}][$_\p{L}\p{M}\p{N}]*/gu)) {
    const label = match[0]
    if (owner) {
      const dot = match.index - (text[match.index - 2] === '?' ? 2 : 1)
      if (
        text[match.index - 1] !== '.' ||
        !text.endsWith(owner, dot) ||
        /[$\w]/.test(text[dot - owner.length - 1] ?? '')
      )
        continue
    }
    if (label === word || label.length < 2 || label.length > 80 || seen.has(label)) continue
    seen.add(label)
    result.push({ label, kind: 'Text' })
    if (result.length - hints.length >= 512) break
  }
  return result
}

function vocabulary(id: string, grammar?: Grammar) {
  const result = new Map<string, Hint>()
  function add(hints: Hint[]) {
    for (const hint of hints) result.set(hint.label, hint)
  }
  for (const entries of [grammar?.keywords, grammar?.typeKeywords, grammar?.phpKeywords]) {
    if (Array.isArray(entries)) add(entries.map((label) => ({ label, kind: 'Keyword' })))
  }
  for (const entries of [grammar?.builtins, grammar?.builtinFunctions]) {
    if (Array.isArray(entries)) add(entries.map((label) => ({ label, kind: 'Function' })))
  }
  add(words(keywords[id], 'Keyword'))
  add(words(functions[id], 'Function'))
  add(Object.keys(members[id] ?? {}).map((label) => ({ label, kind: 'Module' })))
  add(languageSnippets(id))
  return [...result.values()]
}

const styleLanguages = new Set(['css', 'less', 'scss'])

type Word = { startColumn: number; endColumn: number; word: string }

// CSS tokenization treats the colon in "display:fl" as part of ":fl".
// The colon belongs to the declaration and must survive accepting a value.
export function completionTarget(id: string, line: string, column: number, word: Word | null) {
  let start = word?.startColumn ?? column
  const end = word?.endColumn ?? column
  if (styleLanguages.has(id) && word?.word.startsWith(':') && column > start) start++
  const before = line.slice(Math.max(0, start - 129), start - 1)
  return { start, end, before, after: line.charAt(end - 1), word: line.slice(start - 1, end - 1) }
}

type Context = { before?: string; after?: string; word?: string; text?: string; trigger?: string }

export function createCompletions(definitions: readonly Definition[]) {
  const cache = new Map<string, Promise<Hint[]>>()
  return async function complete(
    id: string,
    { before = '', after = '', trigger, text = '', word = '' }: Context,
  ): Promise<Hint[]> {
    if (before.endsWith('.')) {
      const owner = /([$_\p{L}][$_\p{L}\p{N}]*)\??\.$/u.exec(before)?.[1]
      if (!owner) return []
      const modules = members[id]
      const methods = modules && Object.hasOwn(modules, owner) ? modules[owner] : undefined
      const hints = words(methods, 'Method').map((hint) =>
        after === '(' ? hint : { ...hint, snippet: hint.label + '($0)' },
      )
      return withIdentifiers(hints, text, word, owner)
    }
    if (id === 'html' && before.endsWith('<')) {
      return tags.map((label) => ({
        label,
        kind: 'Snippet',
        snippet: after === '>' ? label : voidTags.has(label) ? label + '>$0' : label + '>$0</' + label + '>',
      }))
    }
    if (styleLanguages.has(id)) {
      const property = /([\w-]+)\s*:\s*$/.exec(before)?.[1]
      if (property)
        return words(Object.hasOwn(cssValues, property) ? cssValues[property] : undefined, 'Keyword')
      if (trigger) return []
      return properties.map((label) => ({
        label,
        kind: 'Property',
        snippet: after === ':' ? label : label + ': $0;',
      }))
    }
    if (trigger) return []
    let pending = cache.get(id)
    if (!pending) {
      const definition = definitions.find((item) => item.id === id)
      pending = Promise.resolve(definition?.loader?.()).then(
        (module) => vocabulary(id, module?.language),
        () => vocabulary(id),
      )
      cache.set(id, pending)
    }
    return withIdentifiers(await pending, text, word)
  }
}
