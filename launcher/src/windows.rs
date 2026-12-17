use std::ffi::OsString;
use std::io;
use std::path::Path;
use std::process::{self, Command};

use windows_sys::Win32::Foundation::HANDLE;
use windows_sys::core::BOOL;
use windows_sys::Win32::System::Console::{CTRL_BREAK_EVENT, CTRL_C_EVENT, SetConsoleCtrlHandler};
use windows_sys::Win32::System::JobObjects::{
    AssignProcessToJobObject, CreateJobObjectW, JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
    JOBOBJECT_EXTENDED_LIMIT_INFORMATION, JobObjectExtendedLimitInformation, SetInformationJobObject,
};
use windows_sys::Win32::System::LibraryLoader::{GetModuleHandleW, GetProcAddress};
use windows_sys::Win32::System::SystemInformation::{IMAGE_FILE_MACHINE_AMD64, IMAGE_FILE_MACHINE_ARM64};
use windows_sys::Win32::System::Threading::GetCurrentProcess;

pub fn native_platform() -> String {
    type IsWow64Process2 = unsafe extern "system" fn(HANDLE, *mut u16, *mut u16) -> BOOL;
    let kernel32: Vec<u16> = "kernel32.dll\0".encode_utf16().collect();
    unsafe {
        let module = GetModuleHandleW(kernel32.as_ptr());
        if !module.is_null() {
            if let Some(f) = GetProcAddress(module, c"IsWow64Process2".as_ptr().cast()) {
                let f: IsWow64Process2 = std::mem::transmute(f);
                let (mut process, mut native) = (0u16, 0u16);
                if f(GetCurrentProcess(), &mut process, &mut native) != 0 {
                    match native {
                        IMAGE_FILE_MACHINE_ARM64 => return "windows-aarch64".into(),
                        IMAGE_FILE_MACHINE_AMD64 => return "windows-x86_64".into(),
                        _ => {}
                    }
                }
            }
        }
    }
    format!("{}-{}", super::OS, super::ARCH)
}

unsafe extern "system" fn leave_to_payload(event: u32) -> BOOL {
    (event == CTRL_C_EVENT || event == CTRL_BREAK_EVENT).into()
}

pub fn run_and_exit(target: &Path, args: Vec<OsString>) -> io::Error {
    // The payload gets Ctrl-C and Ctrl-Break from the console itself and
    // decides; a job that dies with the launcher takes the payload along, as
    // exec would on Unix.
    unsafe {
        SetConsoleCtrlHandler(Some(leave_to_payload), 1);
        let job = CreateJobObjectW(std::ptr::null(), std::ptr::null());
        if !job.is_null() {
            let mut info: JOBOBJECT_EXTENDED_LIMIT_INFORMATION = std::mem::zeroed();
            info.BasicLimitInformation.LimitFlags = JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE;
            if SetInformationJobObject(
                job,
                JobObjectExtendedLimitInformation,
                (&raw const info).cast(),
                size_of::<JOBOBJECT_EXTENDED_LIMIT_INFORMATION>() as u32,
            ) != 0
            {
                AssignProcessToJobObject(job, GetCurrentProcess());
            }
        }
    }
    match Command::new(target).args(args).status() {
        Ok(status) => process::exit(status.code().unwrap_or(1)),
        Err(e) => e,
    }
}
