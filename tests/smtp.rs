use app::mail::ResetPassword;
use laravel::Application;
use laravel::mail;
use tokio::io::{AsyncBufReadExt, AsyncWriteExt, BufReader};
use tokio::net::TcpListener;
use tokio::task::JoinHandle;

/// A one-message SMTP server: it accepts everything and hands back what the client said.
async fn smtp_server() -> laravel::Result<(u16, JoinHandle<String>)> {
    let listener = TcpListener::bind("127.0.0.1:0").await?;
    let port = listener.local_addr()?.port();
    let session = tokio::spawn(async move {
        let (socket, _) = listener.accept().await.unwrap();
        let (read, mut write) = socket.into_split();
        let mut lines = BufReader::new(read).lines();
        let mut transcript = String::new();
        let mut in_data = false;
        write.write_all(b"220 fake\r\n").await.unwrap();
        while let Some(line) = lines.next_line().await.unwrap() {
            transcript.push_str(&line);
            transcript.push('\n');
            let reply = match line.as_str() {
                "." if in_data => "250 queued",
                _ if in_data => continue,
                "DATA" => "354 go ahead",
                _ => "250 ok",
            };
            write.write_all(format!("{reply}\r\n").as_bytes()).await.unwrap();
            if reply == "250 queued" {
                break;
            }
            in_data = line == "DATA";
        }
        transcript
    });

    Ok((port, session))
}

#[tokio::test]
async fn sesame_mail_goes_out_over_smtp() -> laravel::Result<()> {
    let (port, session) = smtp_server().await?;
    let app: Application = app::testing::configure()
        .with_env("MAIL_MAILER", "smtp")
        .with_env("MAIL_PORT", port.to_string())
        .with_env("MAIL_FROM_ADDRESS", "noreply@sesame.test")
        .create();

    app.scope(async || {
        mail::to("ada@acme.test")
            .send(ResetPassword {
                name: "Ada".to_owned(),
                url: "https://sesame.test/reset".to_owned(),
            })
            .await?;

        let transcript = session.await?;
        assert!(transcript.contains("MAIL FROM:<noreply@sesame.test>"), "{transcript}");
        assert!(transcript.contains("RCPT TO:<ada@acme.test>"), "{transcript}");
        assert!(transcript.contains("https://sesame.test/reset"), "{transcript}");

        Ok(())
    })
    .await
}
