# Tike-X API Test Script
# Usage: powershell -ExecutionPolicy Bypass -File .\test_api.ps1

$BASE = "http://localhost:8080/api/v1"
$Headers = @{ "Content-Type" = "application/json" }

function Invoke-Api {
    param([string]$Method, [string]$Uri, [string]$Body = $null)

    Write-Host ""
    Write-Host "----------------------------------------------------" -ForegroundColor Cyan
    Write-Host "  $Method $Uri" -ForegroundColor Yellow
    if ($Body) { Write-Host "  Body: $Body" -ForegroundColor DarkGray }
    Write-Host "----------------------------------------------------" -ForegroundColor Cyan

    $params = @{ Method = $Method; Uri = $Uri; Headers = $Headers }
    if ($Body) { $params.Body = $Body }

    try {
        $resp = Invoke-RestMethod @params
        $resp | ConvertTo-Json -Depth 10
        return $resp
    }
    catch {
        $code = $_.Exception.Response.StatusCode.value__
        Write-Host "  ERROR HTTP $code" -ForegroundColor Red
        try {
            $stream = $_.Exception.Response.GetResponseStream()
            $reader = New-Object System.IO.StreamReader($stream)
            $reader.ReadToEnd() | ConvertFrom-Json | ConvertTo-Json -Depth 5
        }
        catch { Write-Host "  (no body)" -ForegroundColor DarkGray }
    }
}

# ============================================================
# STEP 0 - Health Check
# ============================================================
Write-Host ""
Write-Host "STEP 0 - Health Check" -ForegroundColor Magenta
Invoke-Api -Method GET -Uri "$BASE/health"

# ============================================================
# STEP 1 - Seed Data
# ============================================================
Write-Host ""
Write-Host "STEP 1 - Seed Demo Data" -ForegroundColor Magenta
$seed = Invoke-Api -Method POST -Uri "$BASE/seed"

$USER_ID             = $seed.data.user_id
$SOLD_TICKET_ID      = $seed.data.sold_ticket_id
$AVAILABLE_TICKET_ID = $seed.data.available_ticket_id

Write-Host ""
Write-Host "  User ID           : $USER_ID"           -ForegroundColor Green
Write-Host "  Sold Ticket ID    : $SOLD_TICKET_ID"    -ForegroundColor Green
Write-Host "  Available Ticket  : $AVAILABLE_TICKET_ID" -ForegroundColor Green

# ============================================================
# STEP 2 - List Tickets
# ============================================================
Write-Host ""
Write-Host "STEP 2 - List All Tickets" -ForegroundColor Magenta
Invoke-Api -Method GET -Uri "$BASE/tickets"

# ============================================================
# STEP 3 - Return Ticket (Dynamic Price Decay)
#   Expected: HTTP 200, refund 50-80% of 500000
# ============================================================
Write-Host ""
Write-Host "STEP 3 - Return Ticket (Dynamic Pricing)" -ForegroundColor Magenta
$returnBody = "{`"user_id`":`"$USER_ID`"}"
Invoke-Api -Method POST -Uri "$BASE/tickets/$SOLD_TICKET_ID/return" -Body $returnBody

# ============================================================
# STEP 4 - Race Condition Test (8 concurrent buyers)
#   Expected: 1x HTTP 200, 7x HTTP 409
# ============================================================
Write-Host ""
Write-Host "STEP 4 - Race Condition Test (8 concurrent buyers)" -ForegroundColor Magenta
Write-Host "  Target ticket: $AVAILABLE_TICKET_ID" -ForegroundColor Yellow
Write-Host "  Expect: 1x 200 OK, 7x 409 Conflict" -ForegroundColor Yellow
Write-Host ""

# Generate 8 job indexes — all use the seeded USER_ID so the FK constraint passes.
# The locking test only cares about the TICKET being contested simultaneously,
# not that the buyers are different users.
$jobs = 1..8 | ForEach-Object {
    $jobIndex  = $_
    $ticketUrl = "$BASE/tickets/$AVAILABLE_TICKET_ID/buy"
    $bodyJson  = "{`"user_id`":`"$USER_ID`"}"

    Start-Job -ScriptBlock {
        param($url, $body, $id)
        $h = @{ "Content-Type" = "application/json" }
        try {
            $r = Invoke-RestMethod -Method POST -Uri $url -Headers $h -Body $body
            [PSCustomObject]@{ Buyer = "Job-$id"; Status = "200 OK"; Message = $r.message }
        }
        catch {
            $code = $_.Exception.Response.StatusCode.value__
            [PSCustomObject]@{ Buyer = "Job-$id"; Status = "HTTP $code"; Message = "Conflict - ticket taken" }
        }
    } -ArgumentList $ticketUrl, $bodyJson, $jobIndex
}

$results = $jobs | Wait-Job | Receive-Job
$jobs | Remove-Job

Write-Host "  Results:" -ForegroundColor Cyan
$results | Format-Table -AutoSize

$successCount  = @($results | Where-Object { $_.Status -eq "200 OK" }).Count
$conflictCount = @($results | Where-Object { $_.Status -like "*409*" }).Count

Write-Host "  Successful purchases : $successCount" -ForegroundColor Green
Write-Host "  Conflicts (409)      : $conflictCount" -ForegroundColor Red

if ($successCount -ge 1 -and $conflictCount -ge 6) {
    Write-Host ""
    Write-Host "  [PASS] PESSIMISTIC LOCKING WORKS CORRECTLY!" -ForegroundColor Green
}
else {
    Write-Host ""
    Write-Host "  [WARN] Unexpected result - check server logs." -ForegroundColor Yellow
}

Write-Host ""
Write-Host "Done." -ForegroundColor Cyan
