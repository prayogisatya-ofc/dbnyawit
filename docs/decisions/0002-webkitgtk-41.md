# 2. WebKitGTK 4.1 on Linux

Accepted. Ubuntu 24.04 no longer has WebKitGTK 4.0, and Ubuntu 22.04 has both. One binary built with the tag `webkit2_41` therefore runs on both, which the package test confirms. Ubuntu 20.04 and older are not supported. The binary needs glibc 2.34.

The release has a `.deb` and a `.tar.gz`. There is no AppImage: it would have to carry WebKitGTK and would exceed the size target.
