# First video shot list

This was the plan for a video recorded by hand. The final video is linked in the README.

At most 3 minutes. Record on the real server, never with fake machines. Say numbers only from `docs/results.md`, or read them off the live screen.

**Before recording**

- End old classes, so there is room for a full one. Create the class "Linux basics" with an easy password.
- Fill it with friends if you can. Have one real phone and one laptop as students.
- Teacher on a 1366 by 768 or larger window, browser zoom 100%, notifications off.
- In the teacher's machine: `for i in $(seq 40); do curl -s localhost:8000; done`. The counter lives only in the shop's memory.

| Time | On screen | Say |
|---|---|---|
| 0:00–0:12 | Teacher's terminal. `curl localhost:8000` twice. The counter goes up. | "This shop is running. Its counter exists only in memory, not in any file." |
| 0:12–0:30 | Dashboard, all tiles sand. Press **Fork class**. Tiles fill with colour. Do not cut. | "One click. Every student gets a copy of this running machine." |
| 0:30–0:50 | Laptop and phone side by side. Each runs `curl localhost:8000`. Same next number on both. | "They did not boot. They carried on from the same moment." |
| 0:50–1:05 | The two memory numbers on the dashboard. | Read them out. "Forks share all the memory nobody has changed." |
| 1:05–1:20 | Student opens `localhost:8000/average` and gets an empty reply, then presses **I'm stuck**. The tile turns black and jumps to the front. | "Someone is stuck." |
| 1:20–1:55 | Split screen. Teacher presses **Debug a copy** and finds the empty-cart bug in `shop.py`. The student keeps typing the whole time. | "This is a live copy of the student's machine. Nothing I do here touches theirs." |
| 1:55–2:10 | Student deletes something important, then **Reset**. Fresh machine, counter back at the start of the lesson. | "Broke it? A new one, in under a second." |
| 2:10–2:35 | The diagram from the README, then `sdk/go`. | "virtax freezes and forks running machines. It had no Go SDK, so we wrote one, and Classfork runs on it." |
| 2:35–2:50 | Numbers table from the README. | One line: students, seconds, server size. |
| 2:50–3:00 | The front page with the link. | "Create a class. No account needed." |

If time runs short, cut 2:35–2:50 first. Never cut 0:12–0:50.
