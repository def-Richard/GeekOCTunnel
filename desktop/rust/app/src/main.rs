#![cfg_attr(target_os = "windows", windows_subsystem = "windows")]

use gpui::{div, prelude::*, px, rgb, App, Application, Bounds, Render, Window, WindowBounds, WindowOptions};

struct GeekOCTunnelApp;

impl Render for GeekOCTunnelApp {
    fn render(&mut self, _window: &mut Window, _cx: &mut gpui::Context<Self>) -> impl IntoElement {
        div()
            .size_full()
            .bg(rgb(0xf6f7f9))
            .p(px(28.0))
            .flex()
            .flex_col()
            .gap(px(14.0))
            .child(div().text_xl().font_weight(gpui::FontWeight::BOLD).child("GeekOCTunnel"))
            .child(div().text_color(rgb(0x5b6472)).child("Rust + GPUI desktop shell"))
            .child(
                div()
                    .mt(px(18.0))
                    .p(px(18.0))
                    .rounded(px(10.0))
                    .bg(rgb(0xffffff))
                    .border_1()
                    .border_color(rgb(0xd9dee7))
                    .child("Rust Core、连接生命周期和平台 Helper 将在此界面接入。"),
            )
    }
}

fn main() {
    Application::new().run(|cx: &mut App| {
        let bounds = Bounds::centered(None, gpui::size(px(960.0), px(640.0)), cx);
        cx.open_window(
            WindowOptions {
                window_bounds: Some(WindowBounds::Windowed(bounds)),
                ..Default::default()
            },
            |_, cx| cx.new(|_| GeekOCTunnelApp),
        ).unwrap();
        cx.activate(true);
    });
}

