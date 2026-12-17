@echo off
setlocal
set arch=x86_64
for /f "tokens=3" %%a in ('reg query "HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Environment" /v PROCESSOR_ARCHITECTURE 2^>nul') do if /i "%%a"=="ARM64" set arch=aarch64
"%~dp0memo.windows-%arch%.exe" %*
exit /b %errorlevel%
