<script lang="ts">
	import { createEventDispatcher } from 'svelte';
	import ForgeTypeSelector from '../ForgeTypeSelector.svelte';
	import Tooltip from '../Tooltip.svelte';
	import CaCertUpload from './CaCertUpload.svelte';

	const dispatch = createEventDispatcher<{
		forgeTypeSelect: 'github' | 'gitea' | 'forgejo';
	}>();

	export let formData = {
		name: '',
		description: '',
		base_url: '',
		api_base_url: '',
		upload_base_url: '',
		ca_cert_bundle: '',
		tools_metadata_url: '',
		use_internal_tools_metadata: false
	};
	export let selectedForgeType: 'github' | 'gitea' | 'forgejo' | '' = 'github';
	export let selectedCertFileName = '';
	export let showForgeTypeSelector = true;
	export let hideNameField = false;
	export let idPrefix = '';

	function handleForgeTypeSelect(event: CustomEvent<'github' | 'gitea' | 'forgejo'>) {
		selectedForgeType = event.detail;
		formData.name = '';
		formData.description = '';
		formData.base_url = '';
		formData.api_base_url = '';
		formData.upload_base_url = '';
		formData.ca_cert_bundle = '';
		formData.tools_metadata_url = '';
		formData.use_internal_tools_metadata = false;
		selectedCertFileName = '';
		dispatch('forgeTypeSelect', event.detail);
	}

	function handleCertSelect(event: CustomEvent<{ base64: string; fileName: string }>) {
		formData.ca_cert_bundle = event.detail.base64;
		selectedCertFileName = event.detail.fileName;
	}

	function handleCertClear() {
		formData.ca_cert_bundle = '';
		selectedCertFileName = '';
	}

	// Internal tools metadata is a Gitea-only option, and it replaces the
	// metadata URL rather than complementing it. Forgejo has no nightly
	// builds to fall back on.
	$: toolsMetadataDisabled = selectedForgeType === 'gitea' && formData.use_internal_tools_metadata;

	$: namePlaceholder =
		selectedForgeType === 'github'
			? 'e.g., github-enterprise or github-com'
			: selectedForgeType === 'gitea'
				? 'e.g., gitea-main or my-gitea'
				: 'e.g., forgejo-main or my-forgejo';

	$: baseURLPlaceholder =
		selectedForgeType === 'github'
			? 'https://github.com or https://github.example.com'
			: selectedForgeType === 'gitea'
				? 'https://gitea.example.com'
				: 'https://forgejo.example.com';

	$: apiBaseURLPlaceholder =
		selectedForgeType === 'gitea'
			? 'https://gitea.example.com/api/v1 (leave empty to use Base URL)'
			: 'https://forgejo.example.com/api/v1 (leave empty to use Base URL)';

	$: toolsMetadataHint =
		selectedForgeType === 'gitea'
			? 'URL where GARM checks for gitea-runner binary downloads and release information. Defaults to https://gitea.com/api/v1/repos/gitea/runner/releases if not specified. Use a custom URL to point to your own tools repository or mirror.'
			: 'URL where GARM checks for forgejo-runner binary downloads and release information. Defaults to https://code.forgejo.org/api/v1/repos/forgejo/runner/releases if not specified. Use a custom URL to point to your own tools repository or mirror.';

	$: toolsMetadataPlaceholder =
		selectedForgeType === 'github'
			? 'https://api.github.com/repos/canonical/github-actions-runner/releases'
			: selectedForgeType === 'gitea'
				? 'https://gitea.com/api/v1/repos/gitea/runner/releases'
				: 'https://code.forgejo.org/api/v1/repos/forgejo/runner/releases';
</script>

{#if showForgeTypeSelector}
	<ForgeTypeSelector
		bind:selectedForgeType
		on:select={handleForgeTypeSelect}
	/>
{/if}

{#if !hideNameField}
<div>
	<label for="{idPrefix}name" class="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
		Endpoint Name <span class="text-red-500">*</span>
	</label>
	<input
		type="text"
		id="{idPrefix}name"
		bind:value={formData.name}
		required
		autocomplete="off"
		class="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500 dark:bg-gray-700 dark:text-white"
		placeholder={namePlaceholder}
	/>
</div>
{/if}

<div>
	<label for="{idPrefix}description" class="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
		Description
	</label>
	<textarea
		id="{idPrefix}description"
		bind:value={formData.description}
		rows="2"
		autocomplete="off"
		class="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500 dark:bg-gray-700 dark:text-white"
		placeholder="Brief description of this endpoint"
	></textarea>
</div>

<div>
	<label for="{idPrefix}base-url" class="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
		Base URL <span class="text-red-500">*</span>
	</label>
	<input
		type="url"
		id="{idPrefix}base-url"
		bind:value={formData.base_url}
		required
		autocomplete="off"
		class="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500 dark:bg-gray-700 dark:text-white"
		placeholder={baseURLPlaceholder}
	/>
</div>

{#if selectedForgeType === 'github'}
	<div>
		<label for="{idPrefix}api-base-url" class="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
			API Base URL <span class="text-red-500">*</span>
		</label>
		<input
			type="url"
			id="{idPrefix}api-base-url"
			bind:value={formData.api_base_url}
			required
			autocomplete="off"
			class="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500 dark:bg-gray-700 dark:text-white"
			placeholder="https://api.github.com or https://github.example.com/api/v3"
		/>
	</div>

	<div>
		<label for="{idPrefix}upload-base-url" class="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
			Upload Base URL
		</label>
		<input
			type="url"
			id="{idPrefix}upload-base-url"
			bind:value={formData.upload_base_url}
			autocomplete="off"
			class="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500 dark:bg-gray-700 dark:text-white"
			placeholder="https://uploads.github.com"
		/>
	</div>
{:else}
	<div>
		<label for="{idPrefix}api-base-url" class="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1">
			API Base URL <span class="text-xs text-gray-500">(optional)</span>
		</label>
		<input
			type="url"
			id="{idPrefix}api-base-url"
			bind:value={formData.api_base_url}
			autocomplete="off"
			class="w-full px-3 py-2 border border-gray-300 dark:border-gray-600 rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500 dark:bg-gray-700 dark:text-white"
			placeholder={apiBaseURLPlaceholder}
		/>
		<p class="text-xs text-gray-500 dark:text-gray-400 mt-1">If empty, Base URL will be used as API Base URL</p>
	</div>
{/if}

<!-- Tools metadata URL: for Gitea this is the only tools source, for GitHub it
     overrides what the endpoint API reports. -->
<div>
	<div class="flex items-center mb-1">
		<label for="{idPrefix}tools-metadata-url" class="block text-sm font-medium {toolsMetadataDisabled ? 'text-gray-400 dark:text-gray-500' : 'text-gray-700 dark:text-gray-300'}">
			Tools Metadata URL <span class="text-xs text-gray-500">(optional)</span>
		</label>
		<div class="ml-2">
			<Tooltip
				title="Tools Metadata URL"
				content={selectedForgeType === 'github'
					? 'A GitHub API compatible releases URL publishing runner binaries. The tools it publishes override the ones the endpoint API reports, for the OS/arch combos it covers. Use it to run architectures GitHub does not build runners for, such as ppc64le or s390x, by pointing GARM at a third party build like canonical/github-actions-runner. A URL served by the forge itself is fetched with this endpoint credentials, so it is not subject to the anonymous rate limit. Any other host is fetched anonymously.'
					: toolsMetadataHint}
				position="top"
				width="w-80"
			/>
		</div>
	</div>
	<input
		type="url"
		id="{idPrefix}tools-metadata-url"
		bind:value={formData.tools_metadata_url}
		disabled={toolsMetadataDisabled}
		autocomplete="off"
		class="w-full px-3 py-2 border rounded-md focus:outline-none transition-colors {toolsMetadataDisabled ? 'bg-gray-100 dark:bg-gray-800 border-gray-300 dark:border-gray-700 text-gray-400 dark:text-gray-500 cursor-not-allowed' : 'border-gray-300 dark:border-gray-600 focus:ring-2 focus:ring-blue-500 focus:border-blue-500 dark:bg-gray-700 dark:text-white'}"
		placeholder={toolsMetadataPlaceholder}
	/>
	<p class="text-xs {toolsMetadataDisabled ? 'text-gray-400 dark:text-gray-500' : 'text-gray-500 dark:text-gray-400'} mt-1">
		{#if toolsMetadataDisabled}
			Disabled when using internal tools metadata
		{:else if selectedForgeType === 'github'}
			Leave empty to use only the tools the endpoint API reports
		{:else if selectedForgeType === 'gitea'}
			Leave empty to use default Gitea releases URL
		{:else}
			Leave empty to use default Forgejo releases URL
		{/if}
	</p>
</div>

{#if selectedForgeType === 'gitea'}
	<div class="flex items-center">
		<input
			id="{idPrefix}use-internal-tools"
			type="checkbox"
			bind:checked={formData.use_internal_tools_metadata}
			class="h-4 w-4 text-blue-600 focus:ring-blue-500 border-gray-300 dark:border-gray-600 rounded"
		/>
		<label for="{idPrefix}use-internal-tools" class="ml-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
			Use Internal Tools Metadata
		</label>
		<div class="ml-2">
			<Tooltip
				title="Internal Tools Metadata"
				content="When enabled, GARM uses built-in URLs for nightly gitea-runner binaries instead of calling the external tools metadata URL. This is useful in air-gapped environments where runner images already include the binaries and don't need to download them."
				position="top"
				width="w-80"
			/>
		</div>
	</div>
{/if}

<CaCertUpload
	fileName={selectedCertFileName}
	idPrefix="{idPrefix}"
	on:select={handleCertSelect}
	on:clear={handleCertClear}
	on:remove={handleCertClear}
/>
