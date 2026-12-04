# Hands an agent hook event on stdin to `gotest hook <event>`, which holds
# the logic: the PowerShell twin of gotest-hook.sh, for Windows without sh.
# The CLI is the module's `go tool gotest` when go.mod declares the tool,
# else `gotest` on PATH. Without one that knows the hook command, it prints
# nothing. It always exits 0 and never downloads. Runs on Windows
# PowerShell 5.1 and PowerShell 7.

param([string]$HookEvent)

$ErrorActionPreference = 'Stop'
$utf8 = New-Object System.Text.UTF8Encoding $false

# The JSON field the CLI's answer carries its note in.
$context = '"additionalContext":"'

# Note on a bare gotest, set below; JSON-safe as written.
$note = ''

# Emit prints the CLI's answer with the note joined to its context, or the
# note alone in the shape the CLI answers in.
function Emit([string]$answer) {
    $text = $answer
    if ($note -ne '') {
        $at = $answer.IndexOf($context)
        if ($answer -eq '') {
            $text = '{"hookSpecificOutput":{"hookEventName":"PreToolUse",' + $context + $note + '"}}'
        } elseif ($at -ge 0) {
            $cut = $at + $context.Length
            $text = $answer.Substring(0, $cut) + $note + '\n\n' + $answer.Substring($cut)
        }
    }
    if ($text -ne '') {
        $out = [Console]::OpenStandardOutput()
        $bytes = $utf8.GetBytes($text + "`n")
        $out.Write($bytes, 0, $bytes.Length)
        $out.Flush()
    }
}

# Invoke runs exe with args in dir, stdin given, and returns its exit code
# and stdout; stderr is dropped.
function Invoke([string]$exe, [string[]]$arguments, [string]$dir, [string]$stdin) {
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $exe
    $psi.Arguments = $arguments -join ' '
    $psi.WorkingDirectory = $dir
    $psi.UseShellExecute = $false
    $psi.RedirectStandardInput = $true
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.StandardOutputEncoding = $utf8
    $p = [System.Diagnostics.Process]::Start($psi)
    $stdout = $p.StandardOutput.ReadToEndAsync()
    $stderr = $p.StandardError.ReadToEndAsync()
    $bytes = $utf8.GetBytes($stdin)
    try {
        $p.StandardInput.BaseStream.Write($bytes, 0, $bytes.Length)
        $p.StandardInput.Close()
    } catch {
        # A CLI that does not read its input closes it first.
    }
    $p.WaitForExit()
    [void]$stderr.Result
    return @{ Code = $p.ExitCode; Out = $stdout.Result }
}

# Answer runs the hook with the CLI given, once it knows the hook command;
# an older gotest would read "hook" as a package. True when it answered.
function Answer([string]$exe, [string[]]$prefix, [string]$dir) {
    try {
        $help = Invoke $exe ($prefix + @('help', 'hook')) $dir ''
        if (-not $help.Out.StartsWith('gotest hook')) {
            return $false
        }
        $run = Invoke $exe ($prefix + @('hook', $HookEvent)) $dir $inputText
    } catch {
        return $false
    }
    if ($run.Code -ne 0) {
        return $false
    }
    Emit $run.Out.TrimEnd("`r", "`n")
    return $true
}

# ModuleRoot is the directory of the go.mod at or above dir; '' for none.
function ModuleRoot([string]$dir) {
    while ($dir) {
        if (Test-Path -LiteralPath (Join-Path $dir 'go.mod') -PathType Leaf) {
            return $dir
        }
        $dir = Split-Path -Parent $dir
    }
    return ''
}

# DeclaresTool reports whether the go.mod in root declares the gotest tool.
function DeclaresTool([string]$root) {
    foreach ($line in [System.IO.File]::ReadAllLines((Join-Path $root 'go.mod'))) {
        if ($line -cmatch '^\s*(tool\s+)?github\.com/mvrahden/go-test/cmd/gotest\s*$') {
            return $true
        }
    }
    return $false
}

# Application is the path of the program name on PATH; '' for none.
function Application([string]$name) {
    $cmd = Get-Command $name -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($cmd) { return $cmd.Source }
    return ''
}

try {
    $stdinStream = [Console]::OpenStandardInput()
    $inputText = (New-Object System.IO.StreamReader($stdinStream, $utf8)).ReadToEnd()
    $here = (Get-Location).Path

    # Most events are none of gotest's business; skip starting a CLI for them.
    switch ($HookEvent) {
        'post-edit' { if (-not $inputText.Contains('_test.go')) { exit 0 } }
        'pre-shell' { if ($inputText -cnotlike '*go*test*') { exit 0 } }
        'stop' {
            # The end of a turn is audited only in a checkout with a changed
            # or untracked Go file.
            $git = Application 'git'
            if ($git -eq '') { exit 0 }
            $status = Invoke $git @('status', '--porcelain', '--untracked-files=all') $here ''
            if ($status.Code -ne 0) { exit 0 }
            $changed = $false
            foreach ($line in $status.Out.Split("`n")) {
                if ($line.TrimEnd("`r") -cmatch '\.go"?$') { $changed = $true }
            }
            if (-not $changed) { exit 0 }
        }
    }

    $starts = @($here, $env:CLAUDE_PROJECT_DIR) | Where-Object { $_ }

    # A bare gotest word starting a simple command runs the gotest on PATH;
    # in a module that pins the tool, say so. The input is the event's JSON.
    $bareGotest = '("command"\s*:\s*"|&&|\|\||[;|(]|\\n)\s*(([A-Za-z_][A-Za-z0-9_]*=[^\s"]*|env|exec|time)\s+)*gotest(\s|"|;|&|\||\)|$)'
    if ($HookEvent -eq 'pre-shell' -and $inputText -cmatch $bareGotest) {
        foreach ($start in $starts) {
            $root = ModuleRoot $start
            if ($root -eq '') { continue }
            if (DeclaresTool $root) {
                $note = 'This runs the gotest first on PATH, whatever version it is, not the one this module pins in go.mod with its tool line: run `go tool gotest` with the same arguments instead.'
            }
            break
        }
    }

    $env:GOPROXY = 'off'
    $go = Application 'go'
    if ($go -ne '') {
        foreach ($start in $starts) {
            $root = ModuleRoot $start
            if ($root -eq '' -or -not (DeclaresTool $root)) { continue }
            if (Answer $go @('tool', 'gotest') $root) { exit 0 }
        }
    }
    $gotest = Application 'gotest'
    if ($gotest -ne '') {
        if (Answer $gotest @() $here) { exit 0 }
    }
    Emit ''
} catch {
    # A hook never fails the agent's tool.
}
exit 0
