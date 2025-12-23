param(
    [switch]$All,
    [switch]$Security,
    [switch]$Unit,
    [switch]$Integration,
    [switch]$Benchmark,
    [switch]$Fuzz,
    [switch]$Race,
    [switch]$Coverage,
    [switch]$Verbose,
    [string]$FuzzTime = "30s"
)

Write-Host "================================" -ForegroundColor Cyan
Write-Host "  docky-go Test Suite Runner   " -ForegroundColor Cyan
Write-Host "================================" -ForegroundColor Cyan
Write-Host ""

$ErrorActionPreference = "Continue"
$testsFailed = $false

function Run-Test {
    param(
        [string]$Name,
        [string]$Command
    )
    
    Write-Host "Running $Name..." -ForegroundColor Yellow
    Write-Host "Command: $Command" -ForegroundColor DarkGray
    
    Invoke-Expression $Command
    
    if ($LASTEXITCODE -ne 0) {
        Write-Host "✗ $Name FAILED" -ForegroundColor Red
        $script:testsFailed = $true
    } else {
        Write-Host "✓ $Name PASSED" -ForegroundColor Green
    }
    Write-Host ""
}

if (-not ($Security -or $Unit -or $Integration -or $Benchmark -or $Fuzz)) {
    $All = $true
}

$verboseFlag = if ($Verbose) { "-v" } else { "" }
$raceFlag = if ($Race) { "-race" } else { "" }

if ($All -or $Unit) {
    Write-Host "=== Unit Tests ===" -ForegroundColor Cyan
    
    Run-Test "Docker Client Tests" "go test $verboseFlag $raceFlag ./internal/docker"
    Run-Test "Orchestrator Tests" "go test $verboseFlag $raceFlag ./internal/orchestrator"
    Run-Test "Fetcher Tests" "go test $verboseFlag $raceFlag ./internal/fetcher"
    Run-Test "Strategy Tests" "go test $verboseFlag $raceFlag ./internal/fetcher/strategies"
    Run-Test "UI Tests" "go test $verboseFlag $raceFlag ./internal/ui"
    Run-Test "Model Tests" "go test $verboseFlag $raceFlag ./internal/model"
    Run-Test "Log Tests" "go test $verboseFlag $raceFlag ./internal/log"
    Run-Test "Domain Tests" "go test $verboseFlag $raceFlag ./internal/domain"
}

if ($All -or $Security) {
    Write-Host "=== Security Tests ===" -ForegroundColor Cyan
    
    Run-Test "Docker Security Tests" "go test $verboseFlag $raceFlag ./internal/docker -run Security"
    Run-Test "Database Security Tests" "go test $verboseFlag $raceFlag ./internal/fetcher/strategies -run Security"
    Run-Test "Model Security Tests" "go test $verboseFlag $raceFlag ./internal/model -run Security"
}

if ($All -or $Integration) {
    Write-Host "=== Integration Tests ===" -ForegroundColor Cyan
    
    Run-Test "End-to-End Tests" "go test $verboseFlag $raceFlag ./internal/integration"
}

if ($Benchmark) {
    Write-Host "=== Benchmark Tests ===" -ForegroundColor Cyan
    
    Run-Test "Performance Benchmarks" "go test -bench=. -benchmem ./internal/benchmark"
}

if ($Fuzz) {
    Write-Host "=== Fuzzing Tests ===" -ForegroundColor Cyan
    
    Write-Host "Running fuzzing tests for $FuzzTime each..." -ForegroundColor Yellow
    
    Run-Test "Fuzz ParseEnv" "go test -fuzz=FuzzParseEnv -fuzztime=$FuzzTime ./internal/fuzz"
    Run-Test "Fuzz ContainerID" "go test -fuzz=FuzzContainerID -fuzztime=$FuzzTime ./internal/fuzz"
    Run-Test "Fuzz ImageName" "go test -fuzz=FuzzImageName -fuzztime=$FuzzTime ./internal/fuzz"
    Run-Test "Fuzz EnvironmentVariable" "go test -fuzz=FuzzEnvironmentVariable -fuzztime=$FuzzTime ./internal/fuzz"
}

if ($Coverage) {
    Write-Host "=== Coverage Report ===" -ForegroundColor Cyan
    
    Write-Host "Generating coverage report..." -ForegroundColor Yellow
    
    go test -coverprofile=coverage.out ./...
    
    if ($LASTEXITCODE -eq 0) {
        Write-Host "Generating HTML coverage report..." -ForegroundColor Yellow
        go tool cover -html=coverage.out -o coverage.html
        
        Write-Host "Coverage summary:" -ForegroundColor Yellow
        go tool cover -func=coverage.out | Select-Object -Last 1
        
        Write-Host "✓ Coverage report generated: coverage.html" -ForegroundColor Green
    } else {
        Write-Host "✗ Coverage generation failed" -ForegroundColor Red
        $testsFailed = $true
    }
    Write-Host ""
}

Write-Host "================================" -ForegroundColor Cyan
Write-Host "  Test Suite Summary            " -ForegroundColor Cyan
Write-Host "================================" -ForegroundColor Cyan

if ($testsFailed) {
    Write-Host "Some tests FAILED ✗" -ForegroundColor Red
    exit 1
} else {
    Write-Host "All tests PASSED ✓" -ForegroundColor Green
    exit 0
}
