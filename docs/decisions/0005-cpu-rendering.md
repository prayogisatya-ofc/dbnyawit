# 5. CPU rendering in WebKitGTK

Accepted. The application asks WebKitGTK to render on the CPU. On the development machine, which has no GPU, this raised scrolling from 17 to about 60 frames per second and saved about 130 MiB of memory compared with rendering on demand through software OpenGL.

Not measured: a machine with a real GPU, where the other setting could be the better one. It is one line in `main.go`.
