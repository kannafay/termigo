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
$zip = [IO.Compression.ZipFile]::OpenRead($portable.FullName)
try {
    if ($zip.Entries.Count -ne 2 -or !$zip.GetEntry('portable.flag') -or !$zip.GetEntry('Termigo.exe')) {
        throw 'Expected only Termigo.exe and portable.flag at the root of the portable ZIP.'
    }
    $stream = $zip.GetEntry('Termigo.exe').Open()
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

$checksums = foreach ($file in $setup, $portable, $update) {
    $digest = (Get-FileHash -LiteralPath $file.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
    "$digest  $($file.Name)"
}
Set-Content -LiteralPath "$bin/$prefix-SHA256SUMS.txt" -Value $checksums -Encoding ascii
Write-Output "Verified $prefix and wrote SHA256SUMS."
