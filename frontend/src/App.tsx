import { For, Show, createEffect, createResource, createSignal, onCleanup } from "solid-js";
import type { Component } from "solid-js";
import {
  createGame,
  createPlayer,
  fetchGameState,
  fetchGames,
  fetchPlayers,
  startGame,
  stepGame,
  type TableSnapshot
} from "./lib/api";

const App: Component = () => {
  const [players, { refetch: refetchPlayers }] = createResource(fetchPlayers);
  const [games, { refetch: refetchGames }] = createResource(fetchGames);
  const [selectedGameId, setSelectedGameId] = createSignal<number>();
  const [gameState, { refetch: refetchState, mutate: setGameState }] = createResource<TableSnapshot | undefined, number>(
    selectedGameId,
    (id) => fetchGameState(id)
  );

  const [creatingPlayer, setCreatingPlayer] = createSignal(false);
  const [creatingGame, setCreatingGame] = createSignal(false);
  const [error, setError] = createSignal<string>();
  const [autoRefresh, setAutoRefresh] = createSignal(true);

  createEffect(() => {
    if (!autoRefresh()) return;
    const id = setInterval(() => {
      const gameId = selectedGameId();
      if (gameId) {
        refetchState(gameId);
        refetchGames();
      }
    }, 5000);
    onCleanup(() => clearInterval(id));
  });

  const handleCreatePlayer = async (event: SubmitEvent) => {
    event.preventDefault();
    const form = event.currentTarget as HTMLFormElement;
    const formData = new FormData(form);
    const name = String(formData.get("name") ?? "");
    const modelName = String(formData.get("model") ?? "");
    const chips = Number(formData.get("chips") ?? 1000);
    try {
      setCreatingPlayer(true);
      await createPlayer({ name, model_name: modelName, starting_chips: chips });
      form.reset();
      await refetchPlayers();
    } catch (err) {
      if (err instanceof Error) setError(err.message);
    } finally {
      setCreatingPlayer(false);
    }
  };

  const handleCreateGame = async (event: SubmitEvent) => {
    event.preventDefault();
    const form = event.currentTarget as HTMLFormElement;
    const formData = new FormData(form);
    const ids = String(formData.get("playerIds") ?? "")
      .split(",")
      .map((id) => Number(id.trim()))
      .filter(Boolean);
    const bigBlind = Number(formData.get("bigBlind") ?? 20);
    if (ids.length < 2) {
      setError("Select at least two players.");
      return;
    }
    try {
      setCreatingGame(true);
      const game = await createGame({ player_ids: ids, big_blind: bigBlind });
      form.reset();
      await refetchGames();
      setGameState(undefined);
      setSelectedGameId(game.id);
    } catch (err) {
      if (err instanceof Error) setError(err.message);
    } finally {
      setCreatingGame(false);
    }
  };

  const handleStartGame = async () => {
    const id = selectedGameId();
    if (!id) return;
    try {
      const snapshot = await startGame(id);
      setGameState(snapshot);
      await refetchGames();
    } catch (err) {
      if (err instanceof Error) setError(err.message);
    }
  };

  const handleStep = async () => {
    const id = selectedGameId();
    if (!id) return;
    try {
      const { state } = await stepGame(id);
      setGameState(state);
      await refetchGames();
    } catch (err) {
      if (err instanceof Error) setError(err.message);
    }
  };

  return (
    <div class="app">
      <header class="header">
        <h1>Poker Arena</h1>
        <div class="toggles">
          <label>
            <input type="checkbox" checked={autoRefresh()} onChange={(e) => setAutoRefresh(e.currentTarget.checked)} />
            Auto-refresh
          </label>
        </div>
      </header>

      <main class="grid">
        <section class="card">
          <h2>Players</h2>
          <Show when={players()} fallback={<p>Loading players...</p>}>
            {(list) => (
              <ul class="list">
                <For each={list()}>
                  {(player) => (
                    <li>
                      <div>
                        <strong>{player.name}</strong>
                        <small>Model: {player.model_name || "default"}</small>
                      </div>
                      <span>{player.starting_chips} chips</span>
                    </li>
                  )}
                </For>
              </ul>
            )}
          </Show>

          <form class="form" onSubmit={handleCreatePlayer}>
            <h3>Register AI Agent</h3>
            <input name="name" required placeholder="Agent name" />
            <input name="model" placeholder="Model identifier" />
            <input name="chips" type="number" min="100" step="50" value="1000" />
            <button type="submit" disabled={creatingPlayer()}>
              {creatingPlayer() ? "Creating..." : "Create Player"}
            </button>
          </form>
        </section>

        <section class="card">
          <h2>Games</h2>
          <Show when={games()} fallback={<p>Loading games...</p>}>
            {(listAccessor) => {
              const list = listAccessor();
              return (
                <ul class="list">
                  <For each={list}>
                    {(game) => (
                      <li
                        classList={{ active: selectedGameId() === game.id }}
                        onClick={() => {
                          setGameState(undefined);
                          setSelectedGameId(game.id);
                        }}
                      >
                        <div>
                          <strong>Game #{game.id}</strong>
                          <small>{game.status.toUpperCase()}</small>
                        </div>
                        <span>{game.players.map((p) => p.name).join(", ")}</span>
                      </li>
                    )}
                  </For>
                </ul>
              );
            }}
          </Show>

          <form class="form" onSubmit={handleCreateGame}>
            <h3>Start New Game</h3>
            <input
              name="playerIds"
              placeholder="Player IDs (comma separated)"
              title="Provide at least two player IDs"
              required
            />
            <input name="bigBlind" type="number" min="10" step="5" value="20" />
            <button type="submit" disabled={creatingGame()}>
              {creatingGame() ? "Creating..." : "Create Game"}
            </button>
          </form>
        </section>

        <section class="card table-view">
          <Show when={selectedGameId()} fallback={<p>Select a game to view details.</p>}>
            {(idAccessor) => (
              <Show
                when={gameState()}
                fallback={
                  <div class="actions">
                    <button onClick={handleStartGame}>Start Game</button>
                  </div>
                }
              >
                {(stateAccessor) => {
                  const state = stateAccessor();
                  return (
                    <div class="table-details">
                      <header class="table-header">
                        <div>
                          <h2>Table #{state.id}</h2>
                          <span>Stage: {state.stage.toUpperCase()}</span>
                        </div>
                        <div class="table-stats">
                          <span>Pot: {state.pot}</span>
                          <span>Big Blind: {state.big_blind}</span>
                        </div>
                      </header>

                      <div class="community">
                        <h3>Community Cards</h3>
                        <div class="cards">
                          <For each={state.community_cards}>
                            {(card) => (
                              <span class="card-chip">
                                {card.rank}
                                {card.suit.slice(0, 1).toUpperCase()}
                              </span>
                            )}
                          </For>
                          <Show when={state.community_cards.length === 0}>
                            <p>No community cards yet.</p>
                          </Show>
                        </div>
                      </div>

                      <div class="players">
                        <h3>Players</h3>
                        <For each={state.players}>
                          {(player) => (
                            <div class="player-card" classList={{ folded: player.has_folded }}>
                              <div>
                                <strong>{player.name}</strong>
                                <small>ID #{player.id}</small>
                              </div>
                              <div class="player-meta">
                                <span>Chips: {player.chips}</span>
                                <span>Bet: {player.current_bet}</span>
                                <Show when={player.hand.length}>
                                  <div class="hand">
                                    <For each={player.hand}>
                                      {(card) => (
                                        <span class="card-chip">
                                          {card.rank}
                                          {card.suit.slice(0, 1).toUpperCase()}
                                        </span>
                                      )}
                                    </For>
                                  </div>
                                </Show>
                              </div>
                              <Show when={player.has_folded}>
                                <span class="status">Folded</span>
                              </Show>
                              <Show when={player.is_all_in && !player.has_folded}>
                                <span class="status all-in">All In</span>
                              </Show>
                            </div>
                          )}
                        </For>
                      </div>

                      <div class="actions">
                        <button onClick={handleStep} disabled={state.completed}>
                          {state.completed ? "Game Completed" : "Next Move"}
                        </button>
                        <button onClick={() => refetchState(idAccessor())}>Refresh</button>
                      </div>

                      <Show when={state.last_move}>
                        {(move) => (
                          <div class="last-move">
                            <h3>Last Move</h3>
                            <p>
                              Player #{move().player_id} chose <strong>{move().action}</strong>{" "}
                              {move().amount ? `for ${move().amount} chips` : ""}.
                            </p>
                            <Show when={move().reason}>
                              <p class="reason">Reason: {move().reason}</p>
                            </Show>
                          </div>
                        )}
                      </Show>

                      <Show when={state.completed && state.winners && state.winners.length > 0}>
                        <div class="winners">
                          <h3>Winners</h3>
                          <ul>
                            <For each={state.winners}>
                              {(winner) => (
                                <li>
                                  {winner.name} (#{winner.player_id})
                                </li>
                              )}
                            </For>
                          </ul>
                        </div>
                      </Show>
                    </div>
                  );
                }}
              </Show>
            )}
          </Show>
        </section>
      </main>

      <Show when={error()}>
        {(err) => (
          <div class="error" onClick={() => setError(undefined)}>
            {err()}
          </div>
        )}
      </Show>
    </div>
  );
};

export default App;
