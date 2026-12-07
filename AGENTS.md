# Working with this catalog

This repository contains architecture conventions in Markdown. References to Go files, environment files, and workflows describe what to create in the target project. Write guides, prompts, filenames, placeholders, and examples in English. Describe infrastructure by the capability the service needs.

## When building or changing a Go HTTP service

1. Identify the target directory and Go module path. Read the architecture map and build guide, then follow the links for each layer the change touches before proposing a file tree. [Architecture map](go/http/README.md) · [Build guide](go/http/BUILD-GUIDE.md)
2. Choose resources, contracts, and access policies based on the domain requirements. Follow the documented package boundaries, filenames, and registration points. For an existing service, read its own instructions and inspect its wiring first. Use the Go references when making or reviewing implementation decisions. [Best practices](go/BEST-PRACTICES.md) · [Style decisions](go/STYLE-DECISIONS.md)
3. Write the implementation in the target directory. Verify the contracts through the HTTP entry point and report which checks ran.
4. Use the prompts for service creation, version changes, and architecture reviews. [Prompts](go/http/PROMPTS.md)

## When building or changing a Go event worker

Read the [event worker guide](go/event-worker/README.md) in its reading order and follow its [agent rules](go/event-worker/AGENTS.md). The transport is a driver behind the broker contract: pick it in the driver registry, never in domain code.

## When maintaining the catalog

Edit the Markdown guide in the directory responsible for the decision. If the path through the service changes, update the map, the build guide, and links from neighboring layers. Distinguish conventions observed in the reference project from proposed extensions. Use UTF-8 and domain examples a team can replace with its own.
