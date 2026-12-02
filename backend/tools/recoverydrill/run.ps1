# Run only the disposable recovery exercise. Each input is an explicit local path.
param(
    [string]$PolicyFile,
    [string]$Mongod,
    [string]$DatabaseToolsDirectory,
    [string]$MaintenanceExecutable,
    [string]$RunnerTimeout
)
$ErrorActionPreference = 'Stop'
foreach ($parameter in 'PolicyFile', 'Mongod', 'DatabaseToolsDirectory', 'MaintenanceExecutable') {
    if ([string]::IsNullOrWhiteSpace((Get-Variable -Name $parameter -ValueOnly))) {
        throw "Missing recovery drill parameter -$parameter"
    }
}
$policy = (Resolve-Path -LiteralPath $PolicyFile).Path
$server = (Resolve-Path -LiteralPath $Mongod).Path
$toolsDirectory = (Resolve-Path -LiteralPath $DatabaseToolsDirectory).Path
$maintenance = (Resolve-Path -LiteralPath $MaintenanceExecutable).Path
$runner = Join-Path (Split-Path -Parent $PSScriptRoot) 'go.ps1'
$testArguments = @('-C', 'tools/recoverydrill', 'test', '-tags', 'recoverydrill', '-count=1', '-v')
if ($RunnerTimeout) {
    $testArguments += "-timeout=$RunnerTimeout"
}
$testArguments += @('.', '-args', '-drill-config', $policy, '-drill-tools', $toolsDirectory, '-drill-maintenance', $maintenance)
$previousMongod = $env:DOKIDOKI_TEST_MONGOD_EXE
try {
    $env:DOKIDOKI_TEST_MONGOD_EXE = $server
    & $runner @testArguments
    if ($LASTEXITCODE -ne 0) { throw 'Isolated recovery exercise failed. See RECOVERY_EVIDENCE.' }
} finally {
    $env:DOKIDOKI_TEST_MONGOD_EXE = $previousMongod
}
