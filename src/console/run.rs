use std::ffi::OsString;
use std::path::Path;

use laravel::console::{Console, command};
use laravel::prelude::*;
use laravel::process::{OutputKind, Process, RunningProcess};
use laravel::task;

const ROLES: [&[&str]; 3] = [&["serve"], &["queue:work", "--concurrency=8"], &["schedule:work"]];

/// Run the web server, queue worker and scheduler together until stopped.
#[command("sesame:run", long_running)]
pub async fn run(console: &mut Console) -> laravel::Result<u8> {
    let shutdown = console.trap_shutdown()?;
    let exe = std::env::current_exe()?;

    let children = ROLES
        .into_iter()
        .map(|args| start(&exe, args))
        .collect::<laravel::Result<Vec<_>>>()?;

    // Exiting when any role dies lets the container restart them all together...
    let status = loop {
        task::select! {
            () = shutdown.wait() => break 0,
            () = task::sleep(1.seconds()) => {
                if let Some(child) = children.iter().find(|child| !child.running()) {
                    console.error(format!("`{}` exited; stopping the other processes", child.command()));
                    break 1;
                }
            }
        }
    };

    task::map(children, ROLES.len(), async |child| child.stop(25.seconds()).await).await?;

    Ok(status)
}

fn start(exe: &Path, args: &[&str]) -> laravel::Result<RunningProcess> {
    let command = std::iter::once(exe.as_os_str().to_owned()).chain(args.iter().map(OsString::from));

    Process::new(command)
        .forever()
        .quietly()
        .on_output(|output| match output.kind() {
            OutputKind::Stdout => print!("{}", output.text()),
            OutputKind::Stderr => eprint!("{}", output.text()),
        })
        .start()
}
