---
id: FCT-0015
title: The household sign-in gateway asserts the signed-in member on every request
status: active
evidence: "Household sign-in gateway (2026-11-30): after the sign-in check the reverse proxy sets the member's account name, display name, avatar colour, admin and kids flags, and theme, unit and language settings as request headers, and removes any such header the client sent. Lumen listens on the loopback interface only, so these headers reach it only through the gateway."
---

## Statement
Behind the household gateway every request to Lumen carries a trustworthy identity of the signed-in member, including whether an admin marked the account as a kids account. Served directly, without the gateway, requests carry no identity.
