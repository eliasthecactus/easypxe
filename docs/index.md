---
layout: home

hero:
  name: easypxe
  text: Network installs without the setup work
  tagline: A PXE boot server you set up in five minutes and run from a web page. Boot a PC from the network, pick an entry, and Windows or Linux installs itself.
  image:
    src: /logo.svg
    alt: easypxe
  actions:
    - theme: brand
      text: Get started
      link: /guide/introduction
    - theme: alt
      text: How it works
      link: /how-it-works/overview
    - theme: alt
      text: GitHub
      link: https://github.com/eliasthecactus/easypxe

features:
  - icon: 🔌
    title: Next to your DHCP server
    details: By default easypxe only answers network boot clients (proxyDHCP). Nothing changes on your router or Windows Server.
    link: /how-it-works/network-modes
  - icon: 🪟
    title: Windows unattended
    details: Add a Windows 10 or 11 ISO, choose the edition, and easypxe writes the answer file, including scripts, app removal and Wi-Fi.
    link: /how-it-works/windows
  - icon: 🐧
    title: Linux unattended
    details: Ubuntu autoinstall, Debian preseed and RHEL, AlmaLinux, Rocky kickstart from one form.
    link: /how-it-works/linux
  - icon: 🧭
    title: Boot rules
    details: Decide per PC by model, serial number, MAC, IP or firmware what happens at a network boot.
    link: /guide/boot-rules
  - icon: 💽
    title: Boot from disk after the install
    details: A PC that finished its install boots from its disk next time, also during the restarts of Windows Setup.
    link: /how-it-works/decisions
  - icon: 🔒
    title: Secure Boot
    details: The Microsoft-signed shim of iPXE lets Windows and the Linux installers boot with Secure Boot on.
    link: /how-it-works/secure-boot
  - icon: 🩺
    title: Tells you what is wrong
    details: Finds other DHCP and boot servers, names the program that blocks a port, and follows every PC from DHCP to "install finished".
    link: /guide/dashboard
  - icon: 📦
    title: One container or one binary
    details: DHCP, TFTP, HTTP boot, an SMB share for Windows Setup and the web UI. BIOS, UEFI x64, UEFI ARM64 and UEFI HTTP boot.
    link: /guide/install
---

<div class="shots" style="max-width: 1152px; margin: 48px auto 0; padding: 0 24px;">

![The easypxe dashboard](./screenshots/dashboard.png)

</div>
