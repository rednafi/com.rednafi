---
title: "Atelier, not software factory"
slug: atelier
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
atprotoPath: /ai/atelier/
atUri: ""
---

Lately I've been reading a lot about software factories, mostly to understand what the hype
is about and what I'm missing. So far I've been through:

- OpenAI on [harness engineering] and [Symphony]
- Anthropic on [building a C compiler] with 16 agents
- AWS on [AWS Emulator] and [Strands Factory]

Each of them describes something a bit different, and I can only tell you what I mean by the
term. To me, a software factory is a flow that already works, repeated by many agents to
reach one bigger goal. The agents know what correct looks like from the start, and they use
that to verify and fix their own work. They can also deploy the result and test it end to
end with little supervision.

I have nothing against that. I don't write code by hand anymore, because agents do it for
me. A factory goes one step further and has them do it without me around.

> [!PULL]
>
> But for the work I do every day, a fully autonomous software factory just doesn't work.
> Believe me, I tried.

When I take on a large project, the requirements are usually unclear at first, and it's on
me to clear them up. So what works for me is a workshop, or an atelier if you're feeling
fancy. I read the PRD, talk to people, and write an RFC. When it's approved, we break it up
into tickets, and I talk to my manager about the estimates and who else is going to work on
them. Then I pick up one or two tickets at a time and plan each of them with an agent before
it builds anything. I read what comes back, and I stay involved until it's running in
production.

## Apparently, my job is feng shui now

When coding agents first came out, I didn't trust them at all. I'd steer them line by line,
because otherwise they'd make a mess of my whole diff. The models have gotten much better
since then. In OpenAI's [harness engineering] post, a single run can go on for more than six
hours, often while the team is asleep. Since nobody is there to steer the agent, the
environment has to do it instead:

> [A] software engineering team's primary job is no longer to write code, but to design
> environments, specify intent, and build feedback loops that allow Codex agents to do
> reliable work.

So it's basically [feng shui]. You arrange the room to make sure that the agents behave. I
do a bit of it too, and for me, the room is a set of written instructions called [agent
skills]. When an agent keeps making the same mistake, I fix the skill it was following
instead of the code. By now, an agent can take a finished plan and turn it into a pull
request on its own. But I'm not trying to take myself out of the loop, and a factory would
leave very little for me to do.

## But I don't want to work in a factory

I wouldn't mind having a factory, but I wouldn't want to spend my days in one. When I hear
the word, I think of a place that makes the same thing over and over, as fast as it can.
Someone else has already decided what to make, and the people inside just keep the line
moving.

![Charlie Chaplin sprawled over a giant machine in Modern Times][image_1]

I like deciding what to make, and I care about how it's put together. That's my favorite
part of this job, and I still get to do it when an agent writes the code. Calling it a
factory pulverizes all that agency and intention into something mind-numbing. So I call what
I have an atelier, the kind of workshop where an artist works with a few assistants and is
responsible for everything they make. I picked up the word from Armin Ronacher's talk,
[Build the Workshop Before the Software Factory], and it describes how I work with my agents
pretty well.

## Factories can work if you're an oracle

A factory does make a lot of sense when there's something to check the work against, though.
Anthropic's agents could compare their C compiler with GCC, and AWS Emulator is checked
against AWS itself. If I had something like that, I'd let mine keep going too.

I usually don't, because I do what Peter Bourgon calls [industrial programming]. In my case,
that means distributed backends and the product features on top of them. There's no GCC to
compare those with, and a lot of the work is finding out what they should do in the first
place. Marc Brooker describes it well in his post on [spec-driven development]:

> It is extremely rare for a software project to know all of the requirements up-front. It's
> much more common for one of the goals of the development process being to discover
> requirements, most frequently through engaging users in the cycle of feedback.

I threw a swarm of agents at my work anyway. I got back a huge pile of code that was
somewhat correct, and fixing it took me longer than going step by step would have. We didn't
have the requirements right, and we only found that out once we tried to connect one part of
the system to another and it didn't work.

## Living in ambiguity

So a lot of my job is weeding out the ambiguity before any code gets written. For product
work, I read the PRD, if there is one, and sort out the rest with the product people. For
infrastructure, I talk to the people who will actually be using it.

Once I know what to build, I write an RFC that says what will change and which systems are
involved. When the right people have approved it, we turn it into tickets. Each ticket says
what we want, why we want it, and roughly how we'd verify it. We keep them short on purpose.
Anyone overseeing the work should be able to check the broad strokes without getting buried
in details, and those are for the engineers to figure out later.

With the tickets in place, I talk to my manager about how long it'll all take, how many
people we need, and who I want to work with. Then I coordinate with those people on who
picks up what.

Agents help me write the RFC and the tickets with the `x-rfc` and `x-ticket` skills. The
later steps have their own skills too. All of their names start with `x-`, and they're
written as [standard operating procedures] in the format that the Strands team published.
Most of my work goes through the same steps:

![A PRD becomes an RFC, then tickets, then a plan that I refine over and over. x-reify starts subagents and builds it, I read the diff and merge, and it goes to staging and production][image_2]

## So, are we back to waterfall-style planning?

It does look like waterfall. By now, the RFC is approved, all the tickets are there, and we
know who's working on what. But we don't plan all the tickets upfront. I only plan a ticket
when I pick it up, and I pick up one or two at a time.

Planning is when we figure out the details that we kept out of the ticket, because most of
the concrete stuff only turns up once we go through the individual steps. I run `x-plan`
with all the context I have, read the plan that comes back, correct it, and go around again.
This takes longer than anything else I do on a ticket, because the plan has to answer all of
these:

- what does the change have to do, and what's out of scope?
- which existing code can we reuse, and what has to be new?
- what changes in the database and the infrastructure, and in what order do we build it all?
- which tests would fail if the change was wrong?
- what can the agent run outside the tests to prove that it works, and what should it see?
- what are we still unsure about?

> [!PULL]
>
> Verification is the most important part of a plan. I can be a bit vague about how to build
> something, but I have to spell out how the agent will verify that it works.

The frontier models are smart enough by now to work out how to build most things. What they
can't work out on their own is what would convince me that the result is right. So I take
the rough checks from the ticket and refine them with everything we've learned since. The
whole plan then gets attached to the ticket, on Linear or wherever the tickets are, and
that's what the agent works from.

None of it is set in stone, though. If we miss something, the agent can still build the
thing with what we know. Then the pull request shows us what we got wrong, and I update the
plan and the verification steps and have the agent start anew. It's kind of like Bayesian
statistics, where you start with a prior and update it as new evidence comes in.

All this planning takes a lot of judgment, and in a factory, I'd be leaving that to the
agents. The tickets are also so closely related that starting all of them at the same time
typically just creates a mess. I'm faster when I stick to one or two.

## I reify, therefore I am

Once I'm happy with the plan, I run `x-reify`, and the agent starts building from it. The
skill runs a few others until there's a pull request. If you zoom in on the `x-reify` box in
the workflow picture, it looks like this:

![Inside x-reify, the main agent builds, commits, and opens the pull request, and a subagent reviews the change in between][image_3]

The main agent builds the change with `x-impl` and verifies it with the checks from the
plan. Then it commits locally with `x-commit`, so that the reviewer has a fixed version to
look at. The reviewer is a subagent that `x-review` starts with a fresh context. It never
sees the main agent's reasoning, which forces it to make up its own mind, and it runs the
tests and the plan's checks again itself. If it finds a problem, the main agent fixes it,
and only then does `x-pr` push the change and open a draft pull request.

> [!NOTE]
>
> I call it `x-reify` because to reify an idea is to turn it into something concrete. In
> philosophy, the word has a negative connotation, since [reification] is the mistake of
> treating an abstract idea as if it were a real thing. Isn't that what all software is?

## I still do a lot of reading

A few months ago, I was [babysitting my agents]. I'd watch them write and talk back to them
as they went. Now I leave `x-reify` alone, and once it's done, I read everything that it
left me:

- the diff
- the verification results
- the review report
- a lot of slop text from the agents

When I don't understand something in the slop, I run `x-repeat`, and the agent explains it
again in plainer words. The diff goes a lot faster when the plan was good and another agent
has already reviewed the code. When the plan was wrong, reading is how I find out, and the
ticket goes back to planning.

I take a lot of pride in my work, and I don't run `x-merge` until the change is good enough
to put my name on. After that, I'm the one who has to answer for it, because I get paid for
this and the agents don't. There's an old slide, supposedly from an internal IBM training in
1979, that [people keep passing around] for this exact reason:

![A slide that says: A computer can never be held accountable, therefore a computer must never make a management decision][image_7]

## Fearless deployment is paramount

Reading a diff only tells me so much, though. An RFC usually touches more than one system,
and like with the swarm, some mistakes only show up once the systems are connected. To find
them, I need to be able to put everything on staging, and then in production, whenever I
want to:

![After the merge, everything goes to staging, where an agent verifies it first and then a human does. Then it goes to production behind a flag, through a canary and an A/B test, and finally to everyone. Anything wrong goes back to the plan][image_4]

On staging, an agent takes the checks from the tickets and their plans and verifies the
whole thing end to end, and then a human being verifies it again. If either of them finds a
problem, I go back to the plan. Otherwise, the feature goes to production behind a flag,
where users can't reach it yet. To get it to them safely, I also need:

- a canary deployment pipeline, so that a bad change only reaches some of the traffic
- A/B testing, so that we can see how it does with real users
- database migrations that I can run without coordinating with a lot of people

Say a feature needs a new database column, and getting that column into production takes
forever. Then it doesn't help that an agent wrote the code quickly, because the feature
can't go out without the column. I'd rather make the migration easier first than have the
agents write even more code that can't go out.

## Build the workshop before the factory

There's a slide in Armin's talk that sums up how I feel about factories pretty well:

![Armin Ronacher's slide: Before the factory, the atelier. Everyone is trying to build software factories. Most of us, me included, have not learned to use these tools well in the workshop. I care about excellent software that aims higher, not mass-produced slop][image_5]

A factory would be this same flow at a larger scale, with one agent splitting up the work
and many others running `x-reify` on their own piece of it. The flow has to be good by then,
because the agents would repeat its mistakes too. I'd only build a factory for something
greenfield, where I already know what correct looks like. Right now, my skills don't know
anything about the product, and I'd have to hone them for that one goal first. Then I'd stop
reading every diff, and the end-to-end test would have to catch what I normally catch:

![In the atelier, I plan, x-reify builds, and I read the diff. In a factory, the work is split across many x-reify loops that run on their own, and the result is verified end to end until it's done][image_6]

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

[standard operating procedures]:
    https://strandsagents.com/blog/introducing-strands-agent-sops/

[people keep passing around]:
    https://simonwillison.net/2025/Feb/3/a-computer-can-never-be-held-accountable/

[reification]:
    https://en.wikipedia.org/wiki/Reification_(fallacy)

<!-- charlie chaplin sprawled over a giant machine in modern times -->
[image_1]:
    https://blob.rednafi.com/ai/atelier/modern-times-825ab98f4b08.jpg

<!-- image_1: Publicity photo for Modern Times (1936), public domain: https://commons.wikimedia.org/wiki/File:Chaplin_-_Modern_Times.jpg -->

<!-- the whole workflow, from a prd to production -->
[image_2]:
    https://blob.rednafi.com/ai/atelier/whole-workflow-790a64e3713f.svg

<!-- inside x-reify -->
[image_3]:
    https://blob.rednafi.com/ai/atelier/inside-x-reify-448147988016.svg

<!-- staging and production -->
[image_4]:
    https://blob.rednafi.com/ai/atelier/staging-and-production-fdc169c83c5e.svg

<!-- armin ronacher's slide: before the factory, the atelier -->
[image_5]:
    https://blob.rednafi.com/ai/atelier/before-the-factory-eabbe65729bf.png

<!-- image_5: Slide from The Software Atelier by Armin Ronacher: https://mitsuhiko.github.io/talks/the-software-atelier/ -->

<!-- a factory built out of the atelier -->
[image_6]:
    https://blob.rednafi.com/ai/atelier/atelier-to-factory-76fc47647cc2.svg

<!-- a computer can never be held accountable -->
[image_7]:
    https://blob.rednafi.com/ai/atelier/held-accountable-0c5f8ac9f9c0.jpg

<!-- image_7: Found and shared by @bumblebike, via Simon Willison: https://simonwillison.net/2025/Feb/3/a-computer-can-never-be-held-accountable/ -->

<!-- prettier-ignore-end -->
