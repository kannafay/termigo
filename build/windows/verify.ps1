param([Parameter(Mandatory)][string]$Version)

# This check only reads build products. It never starts an installer or uses the user's profile.
$ErrorActionPreference = 'Stop'
$bin = Join-Path $PSScriptRoot '../../bin'
$prefix = "Termigo-$Version-windows-amd64"
$app = Get-Item -LiteralPath "$bin/Termigo.exe"
$setup = Get-Item -LiteralPath "$bin/$prefix-setup.exe"
$update = Get-Item -LiteralPath "$bin/$prefix-update.exe"
$portable = Get-Item -LiteralPath "$bin/$prefix-portable.zip"

foreach ($file in $app, $setup, $update) {
    $info = $file.VersionInfo
    if ($info.ProductName -ne 'Termigo' -or $info.FileVersion -ne $Version -or
        $info.ProductVersion -ne $Version -or $info.FileVersionRaw.ToString() -ne "$Version.0" -or
        $info.ProductVersionRaw.ToString() -ne "$Version.0") {
        throw "Version resource mismatch in $($file.Name)"
    }
}

$hash = (Get-FileHash -LiteralPath $app.FullName -Algorithm SHA256).Hash
if ((Get-FileHash -LiteralPath $update.FullName -Algorithm SHA256).Hash -ne $hash -or $update.Length -gt 128MB) {
    throw 'The update must be the same Termigo.exe and fit the updater size limit.'
}
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
$expectedEntries = @(
    'Termigo/'
    'Termigo/Termigo.exe'
    'Termigo/data/'
    'Termigo/data/cores/'
    'Termigo/data/WebView2/'
)
$zip = [IO.Compression.ZipFile]::OpenRead($portable.FullName)
try {
    $actualEntries = @($zip.Entries | ForEach-Object FullName | Sort-Object)
    if (($actualEntries -join "`n") -cne (($expectedEntries | Sort-Object) -join "`n")) {
        throw "Unexpected portable ZIP layout:`n$($actualEntries -join "`n")"
    }
    $stream = $zip.GetEntry('Termigo/Termigo.exe').Open()
    try {
        if ((Get-FileHash -InputStream $stream -Algorithm SHA256).Hash -ne $hash) {
            throw 'Portable executable mismatch.'
        }
    } finally {
        $stream.Dispose()
    }
} finally {
    $zip.Dispose()
}
$extractDir = Join-Path ([IO.Path]::GetTempPath()) ("termigo-verify-" + [Guid]::NewGuid().ToString('N'))
try {
    [IO.Compression.ZipFile]::ExtractToDirectory($portable.FullName, $extractDir)
    foreach ($rel in 'Termigo/data', 'Termigo/data/cores', 'Termigo/data/WebView2') {
        if (!(Test-Path -LiteralPath (Join-Path $extractDir $rel) -PathType Container)) {
            throw "Portable ZIP did not extract expected directory: $rel"
        }
    }
    $extractedExe = Join-Path $extractDir 'Termigo/Termigo.exe'
    if (!(Test-Path -LiteralPath $extractedExe -PathType Leaf) -or
        (Get-FileHash -LiteralPath $extractedExe -Algorithm SHA256).Hash -ne $hash) {
        throw 'Extracted portable executable mismatch.'
    }
} finally {
    if (Test-Path -LiteralPath $extractDir) { Remove-Item -LiteralPath $extractDir -Recurse -Force }
}

$checksums = foreach ($file in $setup, $portable, $update) {
    $digest = (Get-FileHash -LiteralPath $file.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
    "$digest  $($file.Name)"
}
Set-Content -LiteralPath "$bin/$prefix-SHA256SUMS.txt" -Value $checksums -Encoding ascii
Write-Output "Verified $prefix and wrote SHA256SUMS."
