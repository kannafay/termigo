param(
    [ValidateSet("build","run","package","test","dev","dev-build","dev-run","icons")]
    [string]$Action = "build"
)

$ErrorActionPreference = "Stop"
$oldBin = $env:GOBIN
$oldCgo = $env:CGO_ENABLED
$devRunner = $null
Push-Location -LiteralPath $PSScriptRoot

function Invoke-BuildTool {
    param([string]$File, [string[]]$Arguments)
    & $File @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$File exited with code $LASTEXITCODE" }
}

function New-PortableZip {
    param(
        [Parameter(Mandatory)][string]$AppPath,
        [Parameter(Mandatory)][string]$DestinationPath
    )
    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $destFull = [IO.Path]::GetFullPath($DestinationPath)
    if (Test-Path -LiteralPath $destFull) { Remove-Item -LiteralPath $destFull -Force }
    $zip = [IO.Compression.ZipFile]::Open($destFull, [IO.Compression.ZipArchiveMode]::Create)
    try {
        foreach ($dir in 'Termigo/', 'Termigo/data/', 'Termigo/data/cores/', 'Termigo/data/WebView2/') {
            $entry = $zip.CreateEntry($dir, [IO.Compression.CompressionLevel]::NoCompression)
            $entry.ExternalAttributes = 0x10
        }
        [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile(
            $zip, $AppPath, 'Termigo/Termigo.exe', [IO.Compression.CompressionLevel]::Optimal
        )
    } finally {
        $zip.Dispose()
    }
}

try {
    if ($Action -eq 'dev-run') {
        # A normal quit shuts down Wails and Vite. Only an explicit restart repeats.
        $env:TERMIGO_DEV_RUNNER = '1'
        do {
            & .\bin\dev\Termigo.exe --portable | Out-Host
        } while ($LASTEXITCODE -eq 75)
        exit $LASTEXITCODE
    }
    if ($Action -eq 'dev') {
        # Keep one preview runner alive across the first build and Go restarts.
        $firstRunner = $false
        $devRunner = [System.Threading.Mutex]::new($false, 'Local\Termigo.Dev.9245', [ref]$firstRunner)
        if (!$firstRunner) {
            Write-Output 'Termigo 开发预览已启动，继续使用现有窗口。'
            return
        }
    }
    $env:CGO_ENABLED = '0'
    $env:GOBIN = (New-Item -ItemType Directory -Force -Path 'bin/tools').FullName
    $wails = Join-Path $env:GOBIN 'wails3.exe'
    $wailsVersion = (Get-Content -Raw 'go.mod' | Select-String 'github.com/wailsapp/wails/v3 (v\S+)').Matches[0].Groups[1].Value
    if (!(Test-Path -LiteralPath $wails) -or (go version -m -json $wails | ConvertFrom-Json).Main.Version -ne $wailsVersion) {
        Invoke-BuildTool go @('install', "github.com/wailsapp/wails/v3/cmd/wails3@$wailsVersion")
    }
    if ($Action -eq 'dev') {
        Invoke-BuildTool $wails @('dev','-port','9245')
        return
    }
    $arch = go env GOARCH
    if ($arch -ne 'amd64') { throw 'This build targets Windows x64.' }
    $info = Get-Content -Raw 'build/windows/info.json' | ConvertFrom-Json
    $version = $info.info.'0409'.ProductVersion
    $manifest = [xml](Get-Content -Raw 'build/windows/termigo.exe.manifest')
    if ($version -cnotmatch '^(0|[1-9][0-9]{0,4})(\.(0|[1-9][0-9]{0,4})){2}$' -or
        ($version.Split('.') | Where-Object { [int]$_ -gt 65535 }) -or
        $info.info.'0409'.FileVersion -ne $version -or
        $info.fixed.file_version -ne "$version.0" -or $info.fixed.product_version -ne "$version.0" -or
        $manifest.assembly.assemblyIdentity.version -ne $version) {
        throw 'Check the Windows file, product and manifest versions before building Termigo.'
    }
    $lock = (Get-FileHash -LiteralPath 'frontend/package-lock.json').Hash
    $stamp = 'frontend/node_modules/.termigo-lock'
    if (!(Test-Path $stamp) -or !(Test-Path 'frontend/node_modules/.bin/vite.cmd') -or !(Test-Path 'frontend/node_modules/@jsquash/oxipng') -or (Get-Content $stamp -Raw).Trim() -ne $lock) {
        Invoke-BuildTool npm.cmd @('ci','--prefix','frontend','--no-audit','--no-fund')
        Set-Content -LiteralPath $stamp -Value $lock -Encoding ASCII
    }
    if ($Action -eq 'icons') {
        Invoke-BuildTool go @('run','./build/icons','-force')
        return
    }
    Invoke-BuildTool go @('run','./build/icons')
    Invoke-BuildTool $wails @('generate','bindings','-ts','-i','./cmd/termigo')
    Invoke-BuildTool $wails @('generate','syso','-arch',$arch,'-icon','build/windows/termigo.ico','-info','build/windows/info.json','-manifest','build/windows/termigo.exe.manifest','-out',"cmd/termigo/termigo_windows_$arch.syso")
    if ($Action -eq 'dev-build') {
        Invoke-BuildTool go @('build','-buildvcs=false','-ldflags','-H windowsgui','-o','bin/dev/Termigo.exe','./cmd/termigo')
        return
    }
    Invoke-BuildTool npm.cmd @('run','build','--prefix','frontend')
    Invoke-BuildTool go @('run','./build/assets')
    if ($Action -in @('test','package')) {
        Invoke-BuildTool go @('test','-tags=production','-count=1','./frontend')
        Invoke-BuildTool node @('--test','frontend/scripts/*.test.mjs')
        Invoke-BuildTool go @('vet','-tags=integration','./...')
        Invoke-BuildTool go @('test','-tags=integration','-count=1','-timeout','60s','./...')
        if ($Action -eq 'test') { return }
    }
    $app = Join-Path $PSScriptRoot 'bin/Termigo.exe'
    $flags = "-s -w -H windowsgui -X github.com/kannafay/termigo/internal/config.version=$version"
    Invoke-BuildTool go @('build','-trimpath','-tags','production','-buildvcs=false','-ldflags',$flags,'-o',$app,'./cmd/termigo')
    Write-Output "Built $app"
    if ($Action -eq 'run') {
        Start-Process -FilePath $app -ArgumentList '--portable=false' -WindowStyle Normal
    }
    if ($Action -eq 'package') {
        $prefix = "Termigo-$version-windows-$arch"
        New-PortableZip -AppPath $app -DestinationPath (Join-Path $PSScriptRoot "bin/$prefix-portable.zip")
        $nsis=Join-Path $env:GOBIN 'nsis/nsis-3.13/makensis.exe'
        if (!(Test-Path $nsis)) {
            $nsis = (Get-Command makensis.exe -ErrorAction SilentlyContinue).Source
            if (!$nsis) { $nsis = Join-Path ${env:ProgramFiles(x86)} 'NSIS/makensis.exe' }
        }
        if (!(Test-Path $nsis)) { throw 'NSIS 3 is required to build the Windows installer. The portable ZIP is ready.' }
        Invoke-BuildTool $nsis @('/V2','/INPUTCHARSET','UTF8',"/DVERSION=$version","/DPREFIX=$prefix",'build/windows/installer.nsi')
        # All three packages use the same executable. Only NSIS registers its installation.
        Copy-Item -LiteralPath $app -Destination "bin/$prefix-update.exe" -Force
        & "$PSScriptRoot/build/windows/verify.ps1" -Version $version
        Write-Output "Packaged bin/$prefix-portable.zip, bin/$prefix-setup.exe and bin/$prefix-update.exe"
    }
} finally {
    if ($null -ne $devRunner) { $devRunner.Dispose() }
    $env:GOBIN=$oldBin
    $env:CGO_ENABLED=$oldCgo
    Pop-Location
}
