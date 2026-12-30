use socl_engine::ipc;
use std::fs::OpenOptions;
use std::os::unix::fs::PermissionsExt;
use std::path::Path;
use std::time::Duration;
use tokio::net::UnixListener;
use tracing_subscriber::EnvFilter;

#[tokio::main]
async fn main() {
    tracing_subscriber::fmt()
        .with_env_filter(EnvFilter::from_default_env().add_directive("info".parse().unwrap()))
        .init();

    let sock_path = std::env::var("ENGINE_SOCK").unwrap_or_else(|_| "/tmp/socl-engine.sock".into());
    let lock_path = format!("{sock_path}.lock");

    // Hold an exclusive lockfile so a second instance can never hijack the socket path.
    let lock_file = OpenOptions::new()
        .create(true)
        .truncate(false)
        .write(true)
        .open(&lock_path)
        .expect("failed to open engine lockfile");
    lock_file
        .try_lock()
        .expect("another socl-engine instance already owns ENGINE_SOCK");

    if Path::new(&sock_path).exists() {
        let _ = std::fs::remove_file(&sock_path);
    }

    let listener = UnixListener::bind(&sock_path).expect("failed to bind unix domain socket");
    std::fs::set_permissions(&sock_path, std::fs::Permissions::from_mode(0o600))
        .expect("failed to chmod unix domain socket to 0600");
    tracing::info!("socl-engine listening on unix://{sock_path} (mode 0600)");

    let state = ipc::AppState::default();
    state.spawn_sweeper();
    let app = ipc::router(state.clone());

    let shutdown_state = state.clone();
    axum::serve(listener, app)
        .with_graceful_shutdown(async move {
            shutdown_signal().await;
            tracing::info!("shutdown signal received, cancelling waiting jobs and draining");
            shutdown_state.begin_shutdown();
        })
        .await
        .expect("socl-engine server failed");

    state.drain(Duration::from_secs(10)).await;
    let _ = std::fs::remove_file(&sock_path);
    drop(lock_file);
}

async fn shutdown_signal() {
    let ctrl_c = async {
        let _ = tokio::signal::ctrl_c().await;
    };
    #[cfg(unix)]
    let terminate = async {
        let mut sig = tokio::signal::unix::signal(tokio::signal::unix::SignalKind::terminate())
            .expect("failed to install SIGTERM handler");
        sig.recv().await;
    };
    #[cfg(not(unix))]
    let terminate = std::future::pending::<()>();
    tokio::select! {
        _ = ctrl_c => {},
        _ = terminate => {},
    }
}
