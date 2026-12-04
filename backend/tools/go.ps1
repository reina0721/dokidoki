# Native Go arguments bypass Task templating (including go list -f '{{...}}').
$ErrorActionPreference = 'Stop'
$project = Split-Path -Parent $PSScriptRoot
$cache = Join-Path $project '.cache'

function Get-TaskExecutable {
    $version = 'v3.54.0'
    $dir = Join-Path $cache "tools/task-$version"
    $exe = Join-Path $dir 'task.exe'
    if ([IO.File]::Exists($exe)) { return $exe }

    $arch = [Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
    $assets = @{
        X64 = @('amd64', '837f42f71899ea41d07a47acc81d4d6ea80cb41c68292345f915c656473efcb7')
        Arm64 = @('arm64', '4618ea027582738a056af9a5b78086c402e93c82c1c67df0eab2d20c649608e2')
    }
    if (-not $assets.ContainsKey($arch)) { throw "No Task binary configured for Windows $arch" }
    $cpu, $digest = $assets[$arch]
    [IO.Directory]::CreateDirectory($dir) | Out-Null
    $tmp = Join-Path $env:GOTMPDIR ([Guid]::NewGuid().ToString())
    $zip = "$tmp.zip"
    try {
        Invoke-WebRequest -UseBasicParsing "https://github.com/go-task/task/releases/download/$version/task_windows_$cpu.zip" -OutFile $zip
        if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $digest) { throw 'Task release SHA-256 mismatch' }
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        $archive = [IO.Compression.ZipFile]::OpenRead($zip)
        try { [IO.Compression.ZipFileExtensions]::ExtractToFile($archive.GetEntry('task.exe'), $tmp) }
        finally { $archive.Dispose() }
        try { [IO.File]::Move($tmp, $exe) }
        catch [IO.IOException] { if (-not [IO.File]::Exists($exe)) { throw } }
        return $exe
    } finally {
        [IO.File]::Delete($tmp)
        [IO.File]::Delete($zip)
    }
}

function Initialize-Checkout([string[]]$GoArgs) {
    $go = if ($env:GO) { $env:GO } else { 'go' }
    $targetOS, $targetArch, $work = $env:GOOS, $env:GOARCH, $env:GOWORK
    $nativeArgs = @('run', './tools/workspace/main.go')
    $start = 0
    $directory = $project
    if ($GoArgs.Count -ge 3 -and $GoArgs[0] -eq '-C') {
        $directory = [IO.Path]::GetFullPath([IO.Path]::Combine($project,$GoArgs[1]))
        $start = 2
    } elseif ($GoArgs.Count -ge 2 -and $GoArgs[0] -like '-C=*') {
        $directory = [IO.Path]::GetFullPath([IO.Path]::Combine($project,$GoArgs[0].Substring(3)))
        $start = 1
    }
    $product = $directory.TrimEnd('\','/') -eq $project.TrimEnd('\','/') -and $GoArgs.Count -gt $start -and $GoArgs[$start] -in @('build','run','test','vet','install')
    $catalogCommand = $GoArgs -contains './tools/extcatalog'
    if ($product -and !$catalogCommand) {
        $nativeArgs += 'check'
        if ($targetOS) { $nativeArgs += @('-goos', $targetOS) }
        if ($targetArch) { $nativeArgs += @('-goarch', $targetArch) }
        for ($i = 1; $i -lt $GoArgs.Count; $i++) {
            if ($GoArgs[$i] -like '-tags=*') { $nativeArgs += @('-tags', $GoArgs[$i].Substring(6)); break }
            if ($GoArgs[$i] -eq '-tags' -and $i+1 -lt $GoArgs.Count) { $nativeArgs += @('-tags', $GoArgs[$i+1]); break }
        }
    }
    try {
        $env:GOWORK = 'off'
        $env:GOOS = $null
        $env:GOARCH = $null
        & $go @nativeArgs
        if ($LASTEXITCODE) { throw 'Workspace or catalog verification failed.' }
    } finally {
        $env:GOWORK = $work
        $env:GOOS = $targetOS
        $env:GOARCH = $targetArch
    }
}

$settings = ConvertFrom-StringData ([IO.File]::ReadAllText((Join-Path $PSScriptRoot 'go.env')))
$previous = @{}
Push-Location -LiteralPath $project
try {
    foreach ($key in $settings.Keys) {
        $previous[$key] = [Environment]::GetEnvironmentVariable($key)
        [Environment]::SetEnvironmentVariable($key, $settings[$key].Replace('${DOKI_GO_CACHE}', $cache))
    }
    [IO.Directory]::CreateDirectory($env:GOTMPDIR) | Out-Null
    [IO.Directory]::CreateDirectory($env:TEST_TELEMETRY_DIR) | Out-Null
    $mode = Join-Path $env:TEST_TELEMETRY_DIR 'mode'
    if (-not [IO.File]::Exists($mode)) {
        try { [IO.File]::WriteAllText($mode, "off`n") }
        catch [IO.IOException] { if (-not [IO.File]::Exists($mode)) { throw } }
    }
    if ($args.Count -eq 1 -and $args[0] -eq 'release') {
        & (Get-TaskExecutable) --temp-dir .cache/task release
    } elseif ($args.Count -eq 2 -and $args[0] -eq '--task') {
        & (Get-TaskExecutable) --temp-dir .cache/task $args[1]
    } else {
        $go = if ($env:GO) { $env:GO } else { 'go' }
        $fast = $false
        $goArgs = @($args)
        if ($goArgs.Count -gt 0 -and $goArgs[0] -eq '-Fast') {
            $fast = $true
            if ($goArgs.Count -gt 1) { $goArgs = @($goArgs[1..($goArgs.Count - 1)]) } else { $goArgs = @() }
        }
        if ($goArgs.Count -gt 0 -and $goArgs[0] -ne 'version') {
            if ($fast) {
                if (-not [IO.File]::Exists((Join-Path $cache 'go.work'))) { Initialize-Checkout @('env') }
            } else {
                Initialize-Checkout $goArgs
            }
        }
        if ($goArgs -contains './tools/extcatalog' -and $goArgs -contains 'run') {
            $catalogArgs = @($goArgs)
            $targetOS, $targetArch = $env:GOOS, $env:GOARCH
            if ($targetOS -and !($goArgs -match '^-goos(=|$)') -and $goArgs -notcontains 'template') { $catalogArgs += @('-goos',$targetOS) }
            if ($targetArch -and !($goArgs -match '^-goarch(=|$)') -and $goArgs -notcontains 'template') { $catalogArgs += @('-goarch',$targetArch) }
            try {
                $env:GOOS = $null
                $env:GOARCH = $null
                & $go @catalogArgs
            } finally {
                $env:GOOS = $targetOS
                $env:GOARCH = $targetArch
            }
        } else { & $go @goArgs }
    }
    $code = $LASTEXITCODE
} finally {
    foreach ($key in $previous.Keys) { [Environment]::SetEnvironmentVariable($key, $previous[$key]) }
    Pop-Location
}
exit $code
