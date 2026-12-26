---
layout: home
title: How Envoy Works
---

A series on how [Envoy](https://github.com/envoyproxy/envoy) works inside. Each post covers one
part (connections, worker threads, filters, HTTP, extensions...) and shows the code that does it.
Every post is a node in a bigger mind-map of Envoy.

All code links point at Envoy **{{ site.envoy.tag }}**
(commit `{{ site.envoy.commit | slice: 0, 10 }}`), so line numbers stay correct as Envoy moves on.
