param(
    [int]$Threshold = 80,
    [switch]$Detailed,
    [switch]$ExportJSON,
    [switch]$CheckThreshold
)

Write-Host "================================" -ForegroundColor Cyan
Write-Host "  Coverage Analysis Tool        " -ForegroundColor Cyan
Write-Host "================================" -ForegroundColor Cyan
Write-Host ""

Write-Host "Running tests with coverage analysis..." -ForegroundColor Yellow
go test -coverprofile=coverage.out -covermode=atomic ./...

if ($LASTEXITCODE -ne 0) {
    Write-Host "✗ Test execution failed" -ForegroundColor Red
    exit 1
}

Write-Host ""
Write-Host "=== Coverage Summary ===" -ForegroundColor Cyan
$coverageOutput = go tool cover -func=coverage.out

$totalLine = $coverageOutput | Select-Object -Last 1
if ($totalLine -match '(\d+\.\d+)%') {
    $overallCoverage = [double]$matches[1]
    
    $color = if ($overallCoverage -ge $Threshold) { "Green" } else { "Red" }
    Write-Host "Overall Coverage: $overallCoverage%" -ForegroundColor $color
    Write-Host "Coverage Threshold: $Threshold%" -ForegroundColor DarkGray
} else {
    Write-Host "Could not parse coverage percentage" -ForegroundColor Red
    exit 1
}

Write-Host ""
Write-Host "=== Package Coverage ===" -ForegroundColor Cyan

$packageCoverage = @{}
foreach ($line in $coverageOutput) {
    if ($line -match '^(.+?)\/([^\/]+\.go):.*?(\d+\.\d+)%$') {
        $package = $matches[1]
        $coverage = [double]$matches[3]
        
        if (-not $packageCoverage.ContainsKey($package)) {
            $packageCoverage[$package] = @{
                Files = @()
                TotalCoverage = 0
                Count = 0
            }
        }
        
        $packageCoverage[$package].Files += @{
            File = $matches[2]
            Coverage = $coverage
        }
        $packageCoverage[$package].TotalCoverage += $coverage
        $packageCoverage[$package].Count++
    }
}

$sortedPackages = $packageCoverage.GetEnumerator() | Sort-Object { $_.Value.TotalCoverage / $_.Value.Count } -Descending

foreach ($pkg in $sortedPackages) {
    $avgCoverage = $pkg.Value.TotalCoverage / $pkg.Value.Count
    $color = if ($avgCoverage -ge $Threshold) { "Green" } elseif ($avgCoverage -ge ($Threshold - 20)) { "Yellow" } else { "Red" }
    
    $packageName = $pkg.Key -replace '.*docky-go/', ''
    Write-Host ("{0,-50} {1,6:N2}%" -f $packageName, $avgCoverage) -ForegroundColor $color
    
    if ($Detailed) {
        foreach ($file in $pkg.Value.Files) {
            $fileColor = if ($file.Coverage -ge $Threshold) { "DarkGreen" } elseif ($file.Coverage -ge ($Threshold - 20)) { "DarkYellow" } else { "DarkRed" }
            Write-Host ("  {0,-48} {1,6:N2}%" -f $file.File, $file.Coverage) -ForegroundColor $fileColor
        }
        Write-Host ""
    }
}

Write-Host ""
Write-Host "=== Low Coverage Areas (< $Threshold%) ===" -ForegroundColor Cyan

$lowCoverageFiles = @()
foreach ($line in $coverageOutput) {
    if ($line -match '^(.+?):.*?(\d+\.\d+)%$' -and $line -notmatch 'total:') {
        $file = $matches[1]
        $coverage = [double]$matches[2]
        
        if ($coverage -lt $Threshold) {
            $lowCoverageFiles += @{
                File = $file -replace '.*docky-go/', ''
                Coverage = $coverage
            }
        }
    }
}

if ($lowCoverageFiles.Count -gt 0) {
    $sortedLowCoverage = $lowCoverageFiles | Sort-Object Coverage
    foreach ($file in $sortedLowCoverage) {
        Write-Host ("{0,-70} {1,6:N2}%" -f $file.File, $file.Coverage) -ForegroundColor Red
    }
} else {
    Write-Host "All files meet the coverage threshold! ✓" -ForegroundColor Green
}

Write-Host ""
Write-Host "=== High Coverage Areas (>= 90%) ===" -ForegroundColor Cyan

$highCoverageFiles = @()
foreach ($line in $coverageOutput) {
    if ($line -match '^(.+?):.*?(\d+\.\d+)%$' -and $line -notmatch 'total:') {
        $file = $matches[1]
        $coverage = [double]$matches[2]
        
        if ($coverage -ge 90) {
            $highCoverageFiles += @{
                File = $file -replace '.*docky-go/', ''
                Coverage = $coverage
            }
        }
    }
}

if ($highCoverageFiles.Count -gt 0) {
    $sortedHighCoverage = $highCoverageFiles | Sort-Object Coverage -Descending
    foreach ($file in $sortedHighCoverage) {
        Write-Host ("{0,-70} {1,6:N2}%" -f $file.File, $file.Coverage) -ForegroundColor Green
    }
} else {
    Write-Host "No files with >= 90% coverage" -ForegroundColor Yellow
}

Write-Host ""
Write-Host "Generating HTML coverage report..." -ForegroundColor Yellow
go tool cover -html=coverage.out -o coverage.html
Write-Host "✓ HTML report saved to: coverage.html" -ForegroundColor Green

if ($ExportJSON) {
    Write-Host ""
    Write-Host "Exporting coverage data to JSON..." -ForegroundColor Yellow
    
    $jsonData = @{
        OverallCoverage = $overallCoverage
        Threshold = $Threshold
        Timestamp = Get-Date -Format "yyyy-MM-dd HH:mm:ss"
        Packages = @{}
    }
    
    foreach ($pkg in $packageCoverage.GetEnumerator()) {
        $jsonData.Packages[$pkg.Key] = @{
            AverageCoverage = $pkg.Value.TotalCoverage / $pkg.Value.Count
            Files = $pkg.Value.Files
        }
    }
    
    $jsonData | ConvertTo-Json -Depth 10 | Out-File -FilePath "coverage.json" -Encoding UTF8
    Write-Host "✓ JSON report saved to: coverage.json" -ForegroundColor Green
}

Write-Host ""
Write-Host "================================" -ForegroundColor Cyan

if ($CheckThreshold) {
    if ($overallCoverage -ge $Threshold) {
        Write-Host "✓ Coverage threshold met: $overallCoverage% >= $Threshold%" -ForegroundColor Green
        exit 0
    } else {
        Write-Host "✗ Coverage below threshold: $overallCoverage% < $Threshold%" -ForegroundColor Red
        Write-Host "  Increase coverage by $($Threshold - $overallCoverage)% to meet threshold" -ForegroundColor Yellow
        exit 1
    }
} else {
    Write-Host "Analysis complete! ✓" -ForegroundColor Green
    exit 0
}
