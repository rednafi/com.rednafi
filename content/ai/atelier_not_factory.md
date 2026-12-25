---
title: "Atelier, not software factory"
slug: atelier-not-factory
date: 2026-12-25
description: >-
    Software factories can work when I already know what correct looks like. For most of my
    work I don't, and this is the atelier I use for it.
tags:
    - Essay
    - AI
    - LLM
aliases: []
discussions: []
mermaid: false
type_label: ""
atprotoPath: /ai/atelier-not-factory/
atUri: "at://did:plc:fgtm2c26vfcj74rfmeggbyqj/site.standard.document/3n5je2tgw7726"
---

![A wooden workbench with hand tools laid out on it, in front of old machines in a vaulted underground room][image_8]

Lately I've been reading a lot about software factories, mostly to understand what the hype
is about and what I'm missing. So far I've been through:

- OpenAI on [harness engineering] and [Symphony]
- Anthropic on [building a C compiler] with 16 agents
- AWS on [AWS Emulator] and [Strands Factory]

Each of them describes something a bit different. To me, a software factory is a flow that
already works, repeated by many agents to reach one bigger goal. The agents know what
correct looks like from the start, and they use that to verify and fix their own work. They
can also deploy the result and test it end to end with little supervision.

I have nothing against factories. I don't write code by hand anymore, because agents do it
for me. A factory goes one step further and has them do it without me around.

> [!PULL]
>
> But for the work I do every day, a fully autonomous software factory just doesn't work.
> Believe me, I tried.

When I take on a large project, the requirements are usually unclear at first, and it's on
me to clear them up. So what works for me is a workshop, or an atelier if you're feeling
fancy.

I read the PRD, talk to people, write an RFC, and break it up into tickets. My manager and I
sort out the estimates and who else is going to work on it. Then I pick up one or two
tickets at a time and plan each of them with an agent before it builds anything. I read what
comes back, and I stay involved until it's running in production.

## Apparently, my job is feng shui now

When coding agents first came out, I didn't trust them at all. I'd steer them line by line,
because otherwise they'd make a mess of my whole diff.

The models have gotten much better since then. In OpenAI's [harness engineering] post, a
single Codex run can go on for more than six hours, often while the team is asleep. Since
nobody is there to correct the agent, the environment has to be convivial enough for it to
verify its own work and fix it in a loop. Building that environment is now the team's job:

> [A] software engineering team's primary job is no longer to write code, but to design
> environments, specify intent, and build feedback loops that allow Codex agents to do
> reliable work.

So it's basically [feng shui]. You arrange the room to make sure that the agents behave. I
do a bit of it too, with my [agent skills]. When an agent keeps making the same mistake, I
fix the skill it was following instead of the code.

By now, an agent can take a finished plan and turn it into a pull request on its own. But
I'm not trying to take myself out of the loop, and a factory would leave very little for me
to do.

## But I don't want to work in a factory

When I hear the word factory, I think of a place that makes the same thing over and over, as
fast as it can. Someone else has already decided what to make, and the people inside just
keep the line moving.

![Charlie Chaplin sprawled over a giant machine in Modern Times][image_1]

I like deciding what to make, and I care about how it's put together. That's my favorite
part of this job, and I still get to do it when an agent writes the code. Calling my setup a
factory pulverizes all that agency and intention into something mind-numbing.

So I call it an atelier, the kind of workshop where an artist works with a few assistants
and is responsible for everything they make. Armin Ronacher reaches for the same word in his
talk, [Build the Workshop Before the Software Factory].

## Factories can work if you have an oracle

A factory does make a lot of sense when there's something to check the work against.
Anthropic's agents could compare their C compiler with GCC, and AWS Emulator is checked
against AWS itself. If I had a GCC for my own work, I'd let my agents keep going too.

But I do what Peter Bourgon calls [industrial programming]. In my case, that means
distributed backends and the product features on top of them. There's no GCC for those, and
a lot of the work is finding out what they should do in the first place. Marc Brooker
describes it well in his post on [spec-driven development]:

> It is extremely rare for a software project to know all of the requirements up-front. It's
> much more common for one of the goals of the development process being to discover
> requirements, most frequently through engaging users in the cycle of feedback.

I threw a swarm of agents at my work anyway. I got back a huge pile of code that was
somewhat correct, but when we tried to connect one part of the system to another, it didn't
work. Fixing it took me longer than going step by step would have.

When we planned the work, we didn't have the requirements right, and we didn't fully know
how to verify it either. We only figured that out once we started building. A factory needs
pretty much all of that upfront, and on my projects, I rarely have it.

## Living in ambiguity

So a lot of my job is weeding out the ambiguity before any code gets written. For product
work, I read the PRD, if there is one, and sort out the rest with the product people. For
infrastructure, I talk to the people who will actually be using it.

Once I know what to build, I write an RFC that says what will change and which systems are
involved. When the right people have approved it, we turn it into tickets. Each ticket says
what we want, why we want it, and roughly how we'd verify it. I keep them short on purpose,
so that anyone overseeing the work can check the broad strokes without getting buried in
details.

Agents help me write the RFC and the tickets with two of [my skills], [`x-rfc`] and
[`x-ticket`]. I have `x-` skills for planning, building, and merging too, all written as
[standard operating procedures] in the format that AWS's Strands team published.

With the tickets in place, I talk to my manager about how long it'll all take, how many
people we need, and who I want to work with. Then I coordinate with those people on who
picks up what. Leaving out all the talking, most of my work goes through these steps, from
the PRD to production:

![A PRD becomes an RFC, then tickets, then a plan that I refine over and over. x-reify builds it and starts a subagent to review it. I read the diff and go back to the plan if it was wrong. Otherwise I merge, and it goes to staging and production][image_2]

## So, are we back to waterfall-style planning?

It does look like waterfall. By the time I plan the first ticket, the RFC is approved, all
the tickets are there, and we know who's working on what. But we don't plan all the tickets
upfront. I only plan a ticket when I pick it up, and I pick up one or two at a time. The
tickets are rarely independent of each other, and starting all of them at once typically
just creates a mess.

When I plan a ticket, I figure out the details that aren't in it yet. Most of them only turn
up once I go through the change step by step. I run [`x-plan`] with all the context I have,
read the plan that comes back, correct it, and go around again. This takes longer than
anything else I do on a ticket, because the plan has to answer all of these:

- what does the change have to do, and what's out of scope?
- which existing code can we reuse?
- what changes in the database and the infrastructure, and in what order?
- which tests would fail if the change was wrong?
- what other checks can the agent run to show that it works, and what should it see?
- what are we still unsure about?

> [!PULL]
>
> Verification is the most important part of a plan. I can be a bit vague about how to build
> something, but I have to spell out how the agent will verify that it works.

The frontier models are smart enough by now to work out how to build most things, but they
don't know what would convince me that the result is right. So I take the rough checks from
the ticket and refine them with everything I've learned since. The whole plan then gets
attached to the ticket, on Linear or wherever the tickets are.

None of it is set in stone, because I still don't know everything upfront. If I miss
something, the agent can still build the thing with what we know. But this time it's only
one ticket, and the pull request shows me what I got wrong before it turns into a huge pile
of code. Then I update the plan, including the checks, and have the agent start anew.

> [!PULL]
>
> It's kind of like Bayesian statistics. The plan is my prior, and every pull request,
> staging run, and failure is new evidence to update it with.

## I reify, therefore I am

Once I'm happy with the plan, I run [`x-reify`], and the agent starts building from it. The
skill runs a few others until there's a pull request. If you zoom in on the [`x-reify`] box
in the workflow picture, it looks like this:

![Inside x-reify, the main agent builds, verifies, and commits the change, and a subagent reviews and verifies it. The main agent fixes what the review found, then opens a draft pull request for me to read][image_3]

The main agent builds the change with [`x-impl`] and verifies it with the tests and the
checks from the plan. I have it commit locally with [`x-commit`] before the review, so that
the review covers one exact version of the code.

Then [`x-review`] starts a subagent with a fresh context. It never sees the main agent's
reasoning and has to make up its own mind, and it runs the tests and the checks again
itself. The main agent fixes whatever the review says has to be fixed, and then [`x-pr`]
pushes the change and opens a draft pull request.

> [!NOTE]
>
> I call it [`x-reify`] because to reify an idea is to turn it into something concrete. In
> philosophy, the word has a negative connotation, since [reification] is the fallacy of
> treating an abstract idea as if it were a real thing. Isn't that what all software is?

## I still do a lot of reading

A few months ago, I was [babysitting my agents]. I'd watch them write and talk back to them
as they went. Now I leave [`x-reify`] alone, and once it's done, I read everything that it
left me:

- the diff
- the verification results
- the review report
- a lot of slop text from the agents

When I don't understand something in the slop, I run [`x-repeat`] to have the agent explain
it again in plainer words, with lots of ASCII diagrams and bullet points. That usually makes
the text tractable.

Reading the diff goes a lot faster when the plan was good and the subagent has already
reviewed the code. But the subagent isn't fully independent, because it works from the same
plan as the main agent. If the plan was wrong, the subagent can miss it too, and I only find
out when I read the diff.

I take a lot of pride in my work, and I don't run [`x-merge`] until the change is good
enough to put my name on. After all, I'm the one who has to answer for it once it goes live,
and I'm the one on-call for it.

![A page that says: A computer can never be held accountable, therefore a computer must never make a management decision][image_7]

## Fearless deployment is paramount

Reading a diff only tells me so much. An RFC usually touches more than one system, and some
mistakes only show up once the systems are connected, like they did with the swarm. To find
them, I need to be able to put everything on staging, and then in production, whenever I
want to:

![After the merge, everything goes to staging, where an agent verifies it first and then a human does. Then it goes to production behind a flag, through a canary and an A/B test, and finally to everyone. Anything wrong on staging goes back to the plan][image_4]

On staging, an agent takes the checks from the tickets and their plans and verifies the
whole thing end to end, and then a human being verifies it again. If either of them finds a
problem, I go back to the plan. Otherwise, the feature goes to production behind a flag,
where users can't reach it yet. To release it to them whenever I want, I also need:

- a canary deployment pipeline, so that a bad change only reaches a small share of the
  traffic
- A/B testing, so that we can compare the users who have the feature with a control group
  that doesn't
- database migrations that I can run without coordinating with a lot of people

Say a feature needs a new database column, and getting that column into production takes
forever. An agent can write the code as fast as it likes, but the migration is still the
bottleneck. I'd rather make migrations easier first than have the agents write even more
code that can't go out.

## Build the workshop before the factory

There's a slide in Armin's talk that puts the atelier before the factory, and I'd go in that
order too:

![Armin Ronacher's slide: Before the factory, the atelier. Everyone is trying to build software factories. Most of us, me included, have not learned to use these tools well in the workshop. I care about excellent software that aims higher, not mass-produced slop][image_5]

If I built a factory, it would be the flow from my atelier at a larger scale. I'd only do it
for a greenfield project where I already know what correct looks like and how to verify it.
My skills know nothing about a project like that right now. I'd have to hone them for that
one goal first, because every agent would repeat the mistakes that are still in them.

Then one agent would split up the work into independent pieces, and many others would each
run [`x-reify`] on one of them. I'd stop reading every diff, and the end-to-end verification
would have to catch what I normally catch:

![In the atelier, I plan, x-reify builds, and I read the diff and merge, or go back to the plan. In a factory, the work is split across many x-reify loops that run on their own, and the result is deployed and verified end to end until it's done][image_6]

I don't get many projects like that, though. Most days, I'm in my atelier, going back and
forth on a plan or reading more blobs of slop from the agents.

<!-- references -->
<!-- prettier-ignore-start -->

[harness engineering]:
    https://openai.com/index/harness-engineering/

[symphony]:
    https://openai.com/index/open-source-codex-orchestration-symphony/

[building a c compiler]:
    https://www.anthropic.com/engineering/building-c-compiler

[aws emulator]:
    https://www.aboutamazon.com/news/aws/how-autonomous-ai-agents-built-aws-emulator

[strands factory]:
    https://strandsagents.com/blog/introducing-strands-factory/

[build the workshop before the software factory]:
    https://www.youtube.com/watch?v=JNexz3Tbiu8

[feng shui]:
    https://en.wikipedia.org/wiki/Feng_shui

[industrial programming]:
    https://peter.bourgon.org/go-for-industrial-programming/

[spec-driven development]:
    https://brooker.co.za/blog/2026/04/09/waterfall-vs-spec.html

[babysitting my agents]:
    /ai/pi-harness/

[agent skills]:
    https://agentskills.io/

[my skills]:
    https://gist.github.com/rednafi/69fef403d2c667de5a0f8a31fda59750

[`x-rfc`]:
    https://gist.github.com/rednafi/69fef403d2c667de5a0f8a31fda59750#file-x-rfc-md

[`x-ticket`]:
    https://gist.github.com/rednafi/69fef403d2c667de5a0f8a31fda59750#file-x-ticket-md

[`x-plan`]:
    https://gist.github.com/rednafi/69fef403d2c667de5a0f8a31fda59750#file-x-plan-md

[`x-reify`]:
    https://gist.github.com/rednafi/69fef403d2c667de5a0f8a31fda59750#file-x-reify-md

[`x-impl`]:
    https://gist.github.com/rednafi/69fef403d2c667de5a0f8a31fda59750#file-x-impl-md

[`x-commit`]:
    https://gist.github.com/rednafi/69fef403d2c667de5a0f8a31fda59750#file-x-commit-md

[`x-review`]:
    https://gist.github.com/rednafi/69fef403d2c667de5a0f8a31fda59750#file-x-review-md

[`x-pr`]:
    https://gist.github.com/rednafi/69fef403d2c667de5a0f8a31fda59750#file-x-pr-md

[`x-repeat`]:
    https://gist.github.com/rednafi/69fef403d2c667de5a0f8a31fda59750#file-x-repeat-md

[`x-merge`]:
    https://gist.github.com/rednafi/69fef403d2c667de5a0f8a31fda59750#file-x-merge-md

[standard operating procedures]:
    https://strandsagents.com/blog/introducing-strands-agent-sops/

[reification]:
    https://en.wikipedia.org/wiki/Reification_(fallacy)

<!-- a workbench in front of old machines -->
[image_8]:
    https://blob.rednafi.com/ai/atelier-not-factory/workbench-ae44e1bd8b17.webp

<!-- image_8: Photo by Peter Herrmann on Unsplash: https://unsplash.com/photos/txBz9oWJUsM -->

<!-- charlie chaplin sprawled over a giant machine in modern times -->
[image_1]:
    https://blob.rednafi.com/ai/atelier-not-factory/modern-times-825ab98f4b08.jpg

<!-- image_1: Publicity photo for Modern Times (1936), public domain: https://commons.wikimedia.org/wiki/File:Chaplin_-_Modern_Times.jpg -->

<!-- the whole workflow, from a prd to production -->
[image_2]:
    https://blob.rednafi.com/ai/atelier-not-factory/whole-workflow-d3d9c42b7bce.svg

<!-- inside x-reify -->
[image_3]:
    https://blob.rednafi.com/ai/atelier-not-factory/inside-x-reify-44d3e9824748.svg

<!-- staging and production -->
[image_4]:
    https://blob.rednafi.com/ai/atelier-not-factory/staging-and-production-1f2a88cbb446.svg

<!-- armin ronacher's slide: before the factory, the atelier -->
[image_5]:
    https://blob.rednafi.com/ai/atelier-not-factory/before-the-factory-eabbe65729bf.png

<!-- image_5: Slide from The Software Atelier by Armin Ronacher: https://mitsuhiko.github.io/talks/the-software-atelier/ -->

<!-- a factory built out of the atelier -->
[image_6]:
    https://blob.rednafi.com/ai/atelier-not-factory/atelier-to-factory-aa2774269d1d.svg

<!-- a computer can never be held accountable -->
[image_7]:
    https://blob.rednafi.com/ai/atelier-not-factory/held-accountable-0c5f8ac9f9c0.jpg

<!-- image_7: Found and shared by @bumblebike, via Simon Willison: https://simonwillison.net/2025/Feb/3/a-computer-can-never-be-held-accountable/ -->

<!-- prettier-ignore-end -->
