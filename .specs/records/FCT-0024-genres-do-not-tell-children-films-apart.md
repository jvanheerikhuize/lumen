---
id: FCT-0024
title: The provider's genres do not tell a children's film from an adult animation; open data has age ratings that do
status: active
review_after: "2027-06-22"
evidence: "Cinemeta, 2026-12-22: at most three genres for each of 12 well-known titles. Toy Story, Finding Nemo, Frozen, Shrek, Inside Out, Up and My Neighbor Totoro are all Animation, Adventure, Comedy, without Family. Wikidata, same day, by IMDb identifier: an age rating for 10 of 11 children's titles (not for the series Bluey), for Night of the Living Dead (16, R) and for Saw (18); none for Rick and Morty and Attack on Titan. Same day, over seven rating systems (FSK, Kijkwijzer, JMK, BAMID, MPA, BBFC, Netflix), strictest counts: Toy Story, Finding Nemo, Totoro, Inside Out and Up 0, Shrek, Frozen, Cars and Toy Story 3 6, Rick and Morty 16 (Netflix), Saw 18; RARS (Russia) rates Shrek 18+ against all others and is left out. Live with a kids identity: 60 of 60 titles of the kids home rows open; a search for Toy Story finds five related titles but not the film."
---

## Statement
1. The metadata provider names at most three genres per title and leaves out Family for many children's films. By genre alone Toy Story and Rick and Morty look the same, so a filter that admits one admits the other. The kids filter demands Family, Kids or Children and therefore hides many suitable films.
2. Wikidata carries age ratings from several countries for most known films, free and without a key, and can be asked by IMDb identifier. Series are often not rated there.
3. One rating system can disagree sharply with all others (RARS on Shrek), so a lookup must name the systems it trusts and take the strictest of them.
