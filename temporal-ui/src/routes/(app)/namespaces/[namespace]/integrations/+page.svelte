<script lang="ts">
  import { page } from '$app/state';
  import { onMount } from 'svelte';

  type Provider = 'gdrive' | 'gemini' | 'zoho-books';
  type ConnectionTab = 'create' | 'manage';

  type GDriveConnection = {
    connectionId: string;
    accountName?: string;
  };

  type GDriveDocument = {
    id: string;
    driveFileId: string;
    name: string;
    mimeType: string;
    size?: number;
    modifiedTime?: string;
    webViewLink?: string;
    contentSkippedReason?: string;
  };

  type GDriveLoadResponse = {
    connectionId: string;
    count: number;
    documents: GDriveDocument[];
    files: GDriveDocument[];
  };

  type GeminiConnection = {
    connectionId: string;
    model?: string;
    promptName?: string;
    configured: boolean;
  };

  type ZohoBooksConnection = {
    connectionId: string;
    organizationId: string;
  };

  const apiBase = import.meta.env.VITE_GDRIVE_OAUTH_API || 'http://localhost:7243';
  const defaultScope = 'https://www.googleapis.com/auth/drive.readonly';
  const defaultRedirectURI = 'http://localhost:8233/integrations/gdrive/callback';
  const defaultGeminiConnectionID = 'gemini-default';
  const defaultGeminiModel = 'gemini-2.5-flash';

  let activeProvider = $state<Provider>('gdrive');
  let connectionTab = $state<ConnectionTab>('create');
  let message = $state('');
  let error = $state('');
  let loading = $state(false);

  let gdriveConnections = $state<GDriveConnection[]>([]);
  let gdriveConnectionId = $state('finance-drive');
  let gdriveAccountName = $state('finance-drive');
  let gdriveOAuthTokenJson = $state('');
  let redirectURI = $state(defaultRedirectURI);
  let scopes = $state(defaultScope);
  let state = $state('');
  let authURL = $state('');
  let oauthClientConfigured = $state(false);
  let oauthClientId = $state('');
  let gdriveFolderIds = $state('');
  let gdriveFileIds = $state('');
  let gdriveMaxFiles = $state(10);
  let gdriveMimeTypes = $state('application/pdf, image/png, image/jpeg');
  let gdriveIncludeContent = $state(false);
  let gdriveLoadResult = $state<GDriveLoadResponse | null>(null);

  let geminiConnections = $state<GeminiConnection[]>([]);
  let geminiConnectionId = $state(defaultGeminiConnectionID);
  let geminiApiKey = $state('');
  let geminiModel = $state(defaultGeminiModel);
  let geminiPromptName = $state('');
  let geminiPrompt = $state('enter your prompt');

  let zohoBooksConnections = $state<ZohoBooksConnection[]>([]);
  let zohoBooksConnectionId = $state('zoho-books-prod');
  let zohoBooksClientId = $state('');
  let zohoBooksClientSecret = $state('');
  let zohoBooksOrganizationId = $state('');

  const namespace = $derived(page.params.namespace);
  const taskSnippet = $derived(JSON.stringify(buildTaskSnippet(), null, 2));

  const request = async <T,>(
    path: string,
    options: RequestInit = {},
  ): Promise<T> => {
    const response = await fetch(`${apiBase}${path}`, {
      ...options,
      headers: {
        'Content-Type': 'application/json',
        ...options.headers,
      },
    });
    if (!response.ok) {
      throw new Error((await response.text()) || `HTTP ${response.status}`);
    }
    return (await response.json()) as T;
  };

  const loadConnections = async () => {
    const [gdrive, gemini, zoho, client] = await Promise.all([
      request<GDriveConnection[]>('/integrations/gdrive/connections'),
      request<GeminiConnection[]>('/integrations/gemini/connections'),
      request<ZohoBooksConnection[]>('/integrations/zoho-books/connections'),
      request<{ configured: boolean; clientId?: string }>(
        '/integrations/gdrive/oauth/client',
      ),
    ]);
    gdriveConnections = gdrive;
    geminiConnections = gemini;
    zohoBooksConnections = zoho;
    oauthClientConfigured = client.configured;
    oauthClientId = client.clientId || '';
  };

  const runAction = async (action: () => Promise<void>) => {
    loading = true;
    error = '';
    message = '';
    try {
      await action();
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    } finally {
      loading = false;
    }
  };

  const saveGDriveConnection = () =>
    runAction(async () => {
      const connection = await request<GDriveConnection>(
        '/integrations/gdrive/connections',
        {
          method: 'POST',
          body: JSON.stringify({
            connectionId: gdriveConnectionId,
            accountName: gdriveAccountName,
            oauthTokenJson: gdriveOAuthTokenJson,
          }),
        },
      );
      gdriveConnectionId = connection.connectionId;
      gdriveAccountName = connection.accountName || connection.connectionId;
      gdriveOAuthTokenJson = '';
      message = `Google Drive connection ${connection.connectionId} saved.`;
      await loadConnections();
    });

  const uploadGDriveTokenJson = (event: Event) =>
    runAction(async () => {
      const input = event.currentTarget as HTMLInputElement;
      const file = input.files?.[0];
      if (!file) {
        return;
      }
      const text = await file.text();
      JSON.parse(text);
      gdriveOAuthTokenJson = text;
      message = `Loaded OAuth token JSON from ${file.name}.`;
      input.value = '';
    });

  const generateOAuthURL = () =>
    runAction(async () => {
      const result = await request<{ authUrl: string }>(
        '/integrations/gdrive/oauth/generate',
        {
          method: 'POST',
          body: JSON.stringify({
            gdriveConnectionId,
            redirectUri: redirectURI,
            scopes: scopes.split(/[,\s]+/).filter(Boolean),
            state,
          }),
        },
      );
      authURL = result.authUrl;
      message = 'Google OAuth URL generated.';
    });

  const loadGDriveData = () =>
    runAction(async () => {
      gdriveLoadResult = await request<GDriveLoadResponse>(
        '/integrations/gdrive/load',
        {
          method: 'POST',
          body: JSON.stringify({
            gdriveConnectionId,
            driveFolderIds: splitInput(gdriveFolderIds),
            driveFileIds: splitInput(gdriveFileIds),
            maxFiles: gdriveMaxFiles,
            mimeTypes: splitInput(gdriveMimeTypes),
            includeContent: gdriveIncludeContent,
          }),
        },
      );
      message = `Loaded ${gdriveLoadResult.count} Google Drive file${gdriveLoadResult.count === 1 ? '' : 's'}.`;
    });

  const saveGeminiConnection = () =>
    runAction(async () => {
      const connection = await request<GeminiConnection>(
        '/integrations/gemini/connections',
        {
          method: 'POST',
          body: JSON.stringify({
            connectionId: geminiConnectionId,
            apiKey: geminiApiKey,
            model: geminiModel,
            promptName: geminiPromptName,
          }),
        },
      );
      geminiConnectionId = connection.connectionId;
      geminiModel = connection.model || geminiModel;
      geminiApiKey = '';
      message = `Gemini connection ${connection.connectionId} saved.`;
      await loadConnections();
    });

  const saveZohoBooksConnection = () =>
    runAction(async () => {
      const connection = await request<ZohoBooksConnection>(
        '/integrations/zoho-books/connections',
        {
          method: 'POST',
          body: JSON.stringify({
            connectionId: zohoBooksConnectionId,
            clientId: zohoBooksClientId,
            clientSecret: zohoBooksClientSecret,
            organizationId: zohoBooksOrganizationId,
          }),
        },
      );
      zohoBooksConnectionId = connection.connectionId;
      zohoBooksOrganizationId = connection.organizationId;
      zohoBooksClientSecret = '';
      message = `Zoho Books connection ${connection.connectionId} saved.`;
      await loadConnections();
    });

  const deleteConnection = (provider: Provider, connectionId: string) =>
    runAction(async () => {
      await request(`/integrations/${provider}/connections/${connectionId}`, {
        method: 'DELETE',
      });
      message = `${connectionId} deleted.`;
      await loadConnections();
    });

  const useConnection = (provider: Provider, connection: GDriveConnection | GeminiConnection | ZohoBooksConnection) => {
    connectionTab = 'create';
    if (provider === 'gdrive') {
      const gdrive = connection as GDriveConnection;
      gdriveConnectionId = gdrive.connectionId;
      gdriveAccountName = gdrive.accountName || gdrive.connectionId;
    } else if (provider === 'gemini') {
      const gemini = connection as GeminiConnection;
      geminiConnectionId = gemini.connectionId;
      geminiModel = gemini.model || defaultGeminiModel;
      geminiPromptName = gemini.promptName || '';
    } else {
      const zoho = connection as ZohoBooksConnection;
      zohoBooksConnectionId = zoho.connectionId;
      zohoBooksOrganizationId = zoho.organizationId;
    }
  };

  function buildTaskSnippet() {
    if (activeProvider === 'gemini') {
      return {
        name: 'gemini_llm',
        taskReferenceName: 'gemini_llm_ref',
        type: 'GEMINI_LLM',
        inputParameters: {
          connectionId: geminiConnectionId,
          model: geminiModel,
          promptname: geminiPromptName,
          prompt: geminiPrompt,
          files: '${gdrive_fetch_ref.output.documents}',
          jsonOutput: true,
        },
      };
    }
    if (activeProvider === 'zoho-books') {
      return {
        name: 'zoho_books_fetch',
        taskReferenceName: 'zoho_books_fetch_ref',
        type: 'ZOHO_BOOKS_FETCH',
        inputParameters: {
          connectionId: zohoBooksConnectionId,
          billNumbers: '${workflow.input.billNumbers}',
          type: '${workflow.input.type}',
        },
      };
    }
    return {
      workflowType: 'gdrive_fetch',
      taskQueue: 'gdrive-integrations',
      input: {
        gdriveConnectionId,
        driveFolderIds: ['<folder-id-or-drive-folder-url>'],
        driveFileIds: [],
        maxFiles: 100,
        mimeTypes: ['application/pdf', 'image/png', 'image/jpeg'],
        includeContent: true,
      },
    };
  }

  function splitInput(value: string) {
    return value.split(/[,\n\r\t ]+/).map((item) => item.trim()).filter(Boolean);
  }

  onMount(() => {
    void runAction(loadConnections);
  });
</script>

<svelte:head>
  <title>Integrations - {namespace}</title>
</svelte:head>

<div class="mx-auto flex w-full max-w-6xl flex-col gap-6 p-6">
  <header class="flex flex-col gap-2">
    <h1 class="text-2xl font-semibold">Integrations</h1>
    <p class="max-w-3xl text-sm text-secondary">
      Create and manage Google Drive, Gemini, and Zoho Books connections for
      workflow tasks.
    </p>
  </header>

  <div class="flex flex-wrap gap-2">
    {#each ['gdrive', 'gemini', 'zoho-books'] as provider}
      <button
        class="rounded border border-primary px-3 py-2 text-sm font-medium {activeProvider === provider ? 'bg-blue-600 text-white' : 'bg-primary'}"
        onclick={() => {
          activeProvider = provider as Provider;
          connectionTab = 'create';
        }}
      >
        {provider === 'gdrive' ? 'Google Drive' : provider === 'gemini' ? 'Gemini' : 'Zoho Books'}
      </button>
    {/each}
  </div>

  <section class="rounded border border-primary bg-primary p-5">
    <div class="mb-5 flex gap-2">
      {#each ['create', 'manage'] as tab}
        <button
          class="rounded border border-primary px-3 py-2 text-sm {connectionTab === tab ? 'bg-secondary font-semibold' : ''}"
          onclick={() => (connectionTab = tab as ConnectionTab)}
        >
          {tab === 'create' ? 'Create' : 'Manage'}
        </button>
      {/each}
    </div>

    {#if activeProvider === 'gdrive' && connectionTab === 'create'}
      <div class="grid gap-4">
        <p class="text-sm text-secondary">
          OAuth client: {oauthClientConfigured ? oauthClientId : 'missing'}
        </p>
        <label class="field">Connection ID<input bind:value={gdriveConnectionId} /></label>
        <label class="field">Account Name<input bind:value={gdriveAccountName} /></label>
        <label class="field">OAuth Token JSON<textarea rows="5" bind:value={gdriveOAuthTokenJson}></textarea></label>
        <label class="field">
          Upload OAuth Token JSON
          <input accept="application/json,.json" type="file" onchange={uploadGDriveTokenJson} />
        </label>
        <div class="flex flex-wrap gap-2">
          <button class="primary" disabled={loading} onclick={saveGDriveConnection}>Save Connection</button>
          <button class="secondary" disabled={loading} onclick={generateOAuthURL}>Generate OAuth URL</button>
        </div>
        <label class="field">Redirect URI<input bind:value={redirectURI} /></label>
        <label class="field">Scopes<input bind:value={scopes} /></label>
        <label class="field">State<input bind:value={state} /></label>
        <div class="mt-2 grid gap-4 border-t border-primary pt-4">
          <h3 class="text-base font-semibold">Load Google Drive Data</h3>
          <label class="field">Folder IDs or URLs<textarea rows="3" bind:value={gdriveFolderIds}></textarea></label>
          <label class="field">File IDs or URLs<textarea rows="2" bind:value={gdriveFileIds}></textarea></label>
          <label class="field">Mime Types<input bind:value={gdriveMimeTypes} /></label>
          <label class="field">Max Files<input min="1" max="1000" type="number" bind:value={gdriveMaxFiles} /></label>
          <label class="inline-flex items-center gap-2 text-sm font-medium">
            <input type="checkbox" bind:checked={gdriveIncludeContent} />
            Include content
          </label>
          <button
            class="primary w-fit"
            disabled={loading || !gdriveConnectionId.trim()}
            onclick={loadGDriveData}
          >
            Load Drive Data
          </button>
        </div>
        {#if authURL}
          <a class="primary w-fit" href={authURL} target="_blank" rel="noreferrer">Open Google OAuth</a>
          <code class="break-all text-xs">{authURL}</code>
        {/if}
        {#if gdriveLoadResult}
          <div class="mt-2 overflow-auto rounded border border-primary">
            <table class="w-full min-w-[720px] text-sm">
              <thead>
                <tr class="border-b border-primary text-left">
                  <th class="px-3 py-2">Name</th>
                  <th class="px-3 py-2">Mime Type</th>
                  <th class="px-3 py-2">Modified</th>
                  <th class="px-3 py-2">Size</th>
                  <th class="px-3 py-2">ID</th>
                </tr>
              </thead>
              <tbody>
                {#each gdriveLoadResult.files as file}
                  <tr class="border-b border-primary">
                    <td class="px-3 py-2">
                      {#if file.webViewLink}
                        <a href={file.webViewLink} target="_blank" rel="noreferrer">{file.name}</a>
                      {:else}
                        {file.name}
                      {/if}
                    </td>
                    <td class="px-3 py-2">{file.mimeType}</td>
                    <td class="px-3 py-2">{file.modifiedTime || '-'}</td>
                    <td class="px-3 py-2">{file.size ?? '-'}</td>
                    <td class="break-all px-3 py-2">{file.driveFileId || file.id}</td>
                  </tr>
                {:else}
                  <tr><td class="px-3 py-3" colspan="5">No files loaded.</td></tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
    {:else if activeProvider === 'gemini' && connectionTab === 'create'}
      <div class="grid gap-4">
        <label class="field">Connection ID<input bind:value={geminiConnectionId} /></label>
        <label class="field">API Key<input type="password" bind:value={geminiApiKey} /></label>
        <label class="field">Model<input bind:value={geminiModel} /></label>
        <label class="field">Prompt Name<input bind:value={geminiPromptName} /></label>
        <label class="field">Prompt<textarea rows="4" bind:value={geminiPrompt}></textarea></label>
        <button class="primary w-fit" disabled={loading} onclick={saveGeminiConnection}>Save Connection</button>
      </div>
    {:else if activeProvider === 'zoho-books' && connectionTab === 'create'}
      <div class="grid gap-4">
        <label class="field">Connection ID<input bind:value={zohoBooksConnectionId} /></label>
        <label class="field">Client ID<input bind:value={zohoBooksClientId} /></label>
        <label class="field">Client Secret<input type="password" bind:value={zohoBooksClientSecret} /></label>
        <label class="field">Organization ID<input bind:value={zohoBooksOrganizationId} /></label>
        <button class="primary w-fit" disabled={loading} onclick={saveZohoBooksConnection}>Save Connection</button>
      </div>
    {:else}
      <div class="overflow-auto">
        <table class="w-full min-w-[640px] text-sm">
          <thead>
            <tr class="border-b border-primary text-left">
              <th class="py-2">Connection ID</th>
              <th class="py-2">Detail</th>
              <th class="py-2">Status</th>
              <th class="py-2 text-right">Actions</th>
            </tr>
          </thead>
          <tbody>
            {#each activeProvider === 'gdrive' ? gdriveConnections : activeProvider === 'gemini' ? geminiConnections : zohoBooksConnections as connection}
              <tr class="border-b border-primary">
                <td class="py-2">{connection.connectionId}</td>
                <td class="py-2">
                  {'accountName' in connection
                    ? connection.accountName || '-'
                    : 'model' in connection
                      ? connection.model || '-'
                      : connection.organizationId}
                </td>
                <td class="py-2">{'configured' in connection ? (connection.configured ? 'Configured' : 'Missing') : 'Saved'}</td>
                <td class="py-2">
                  <div class="flex justify-end gap-2">
                    <button class="secondary" onclick={() => useConnection(activeProvider, connection)}>Use</button>
                    <button class="danger" disabled={loading} onclick={() => deleteConnection(activeProvider, connection.connectionId)}>Delete</button>
                  </div>
                </td>
              </tr>
            {:else}
              <tr><td class="py-3" colspan="4">No connections saved.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}

    {#if message}
      <p class="mt-4 text-sm text-green-700">{message}</p>
    {/if}
    {#if error}
      <p class="mt-4 whitespace-pre-wrap text-sm text-red-600">{error}</p>
    {/if}
  </section>

  <section class="rounded border border-primary bg-primary p-5">
    <h2 class="mb-3 text-lg font-semibold">Task JSON</h2>
    <pre class="overflow-auto rounded border border-primary bg-secondary p-3 text-xs">{taskSnippet}</pre>
  </section>
</div>

<style>
  .field {
    display: grid;
    gap: 0.25rem;
    font-size: 0.875rem;
    font-weight: 500;
  }

  input,
  textarea {
    border: 1px solid var(--color-border-primary);
    border-radius: 0.375rem;
    background: var(--color-background-primary);
    padding: 0.5rem 0.75rem;
    font-weight: 400;
  }

  button,
  a.primary {
    border-radius: 0.375rem;
    padding: 0.5rem 0.875rem;
    font-size: 0.875rem;
    font-weight: 600;
  }

  .primary {
    background: #2563eb;
    color: white;
  }

  .secondary {
    border: 1px solid var(--color-border-primary);
    background: var(--color-background-secondary);
  }

  .danger {
    border: 1px solid #dc2626;
    color: #dc2626;
  }
</style>
