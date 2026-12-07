# Prompts for working with the HTTP style guide

Tell the LLM where it can read the catalog and where it should write the service. Replace the bracketed fields with your requirements. The [architecture map](README.md) shows where each responsibility belongs, and the [build guide](BUILD-GUIDE.md) gives the implementation order.

## Create an HTTP service from scratch

> Use the catalog at **[style guide path or repository]** as the architecture reference. In **[target directory]**, implement Go module **[module path]**, named **[service name]**, to **[service purpose]**.
>
> The operations are **[API version, method, path, input, output, and errors]**. Persistence and integration requirements are **[requirements]**. The access rules are **[who can call which operations]**.
>
> Read the catalog's AGENTS.md, go/http/README.md, and go/http/BUILD-GUIDE.md. Consult go/BEST-PRACTICES.md and go/STYLE-DECISIONS.md when writing and reviewing code. Follow the links for the layers involved. Before editing, identify the target file tree and trace one operation from its version group to its response. Then implement the service in the target directory. Keep routes, controllers, and services together by resource. Follow the guides for repository interfaces, container wiring, contracts, and tests. Use my domain vocabulary. If both v1 and v2 are required, register them separately and preserve the earlier contract.
>
> Run the checks in the build guide. Show the path of one request through the files you created and report the HTTP test results for each version.

## Add a resource to an existing service

> Add **[resource or operation]** to **[target service]**. Follow **[catalog]/go/http/BUILD-GUIDE.md** and the guides for the affected layers. Inspect an existing resource in the target project and use the same registration point. The contract is **[version, method, route, input, response, and errors]**. Preserve the published routes and contracts. Implement the change and its resource tests.

## Publish v2 while supporting v1 clients

> In **[target service]**, the v1 route **[method and path]** currently returns **[existing contract]**. The v2 response should be **[new contract]**. Read the cmd, routes, services, contracts, and tests guides in **[catalog]/go/http/**. Mount v2 as a sibling of v1 and register only the operations specified for v2. Reuse the service and repository where business behavior is shared. Exercise both URLs through the router and demonstrate compatibility with the published v1 response.

## Review an implementation against the architecture

> Compare **[service directory]** against the architecture map and build guide in **[catalog]/go/http/**. Trace **[operation]** from the HTTP request through the repository and back to the response contract. Check the file tree, naming, version registration, layer boundaries, and tests. For each discrepancy, cite the actual file, the relevant guide, its impact, and the smallest correction. Use go/BEST-PRACTICES.md and go/STYLE-DECISIONS.md alongside the documented local conventions. Distinguish supported extensions from changes that break the architecture.
