import {
  For,
  Show,
  createEffect,
  createMemo,
  createResource,
  createSignal,
  onCleanup,
} from "solid-js";
import type { Component } from "solid-js";
import {
  createGame,
  createPlayer,
  fetchGameState,
  fetchGames,
  fetchPlayers,
  startGame,
  type GameSummary,
  type TableSnapshot,
} from "./lib/api";

const TURN_DURATION_MS = 20_000;

const App: Component = () => {
  const [players, { refetch: refetchPlayers }] = createResource(fetchPlayers);
  const [games, { refetch: refetchGames }] = createResource(fetchGames);
  const [selectedGameId, setSelectedGameId] = createSignal<number>();
  const [gameState, { refetch: refetchState, mutate: setGameState }] =
    createResource<TableSnapshot | undefined, number>(selectedGameId, (id) =>
      fetchGameState(id),
    );

  const [creatingPlayer, setCreatingPlayer] = createSignal(false);
  const [creatingGame, setCreatingGame] = createSignal(false);
  const [error, setError] = createSignal<string>();
  const [autoRefresh, setAutoRefresh] = createSignal(true);
  const [now, setNow] = createSignal(Date.now());

  createEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 500);
    onCleanup(() => clearInterval(timer));
  });

  createEffect(() => {
    if (!autoRefresh()) return;
    const id = setInterval(() => {
      const gameId = selectedGameId();
      if (gameId) {
        refetchState(gameId);
        refetchGames();
      }
    }, 2000);
    onCleanup(() => clearInterval(id));
  });

  const selectedGame = createMemo<GameSummary | undefined>(() => {
    const list = games();
    const id = selectedGameId();
    return list?.find((g) => g.id === id);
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
      await createPlayer({
        name,
        model_name: modelName,
        starting_chips: chips,
      });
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

  return (
    <div class="app">
      <header class="header">
        <h1>Poker Arena</h1>
        <div class="toggles">
          <label>
            <input
              type="checkbox"
              checked={autoRefresh()}
              onChange={(e) => setAutoRefresh(e.currentTarget.checked)}
            />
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
            <input
              name="model"
              placeholder="Model identifier (OpenRouter model id)"
            />
            <input
              name="chips"
              type="number"
              min="100"
              step="50"
              value="1000"
            />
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
                        <span>
                          {game.players.map((p) => p.name).join(", ")}
                        </span>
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
          <Show
            when={selectedGameId()}
            fallback={<p>Select a game to view details.</p>}
          >
            {(idAccessor) => (
              <Show
                when={gameState()}
                fallback={
                  <div class="table-placeholder">
                    <Show
                      when={selectedGame()?.status === "running"}
                      fallback={
                        <button onClick={handleStartGame} class="primary">
                          Start Game
                        </button>
                      }
                    >
                      <p>Loading live game state...</p>
                    </Show>
                  </div>
                }
              >
                {(stateAccessor) => {
                  const state = stateAccessor();
                  const playersList = () => state.players;
                  const activePlayerId = () => state.active_player_id;
                  const dealerPlayerId = () => state.dealer_player_id;
                  const turnDeadlineMs = () =>
                    state.turn_deadline ? Date.parse(state.turn_deadline) : 0;
                  const turnStartMs = () =>
                    state.turn_start ? Date.parse(state.turn_start) : 0;
                  const totalDuration = () =>
                    Math.max(
                      turnDeadlineMs() - turnStartMs(),
                      TURN_DURATION_MS,
                    );
                  const remainingMs = () =>
                    Math.max(turnDeadlineMs() - now(), 0);
                  const countdownSeconds = () =>
                    Math.ceil(remainingMs() / 1000);
                  const progress = () =>
                    Math.max(
                      0,
                      Math.min(
                        100,
                        totalDuration() === 0
                          ? 0
                          : (remainingMs() / totalDuration()) * 100,
                      ),
                    );
                  const seatTransform = (angle: number, radius = 180) =>
                    `translate(-50%, -50%) rotate(${angle}deg) translate(0, -${radius}px) rotate(${-angle}deg)`;
                  const maxChips = () =>
                    playersList().reduce(
                      (max, player) =>
                        player.chips > max ? player.chips : max,
                      0,
                    ) || 1;
                  const dealerPlayer = () =>
                    playersList().find(
                      (player) => player.id === dealerPlayerId(),
                    );

                  return (
                    <div class="table-details">
                      <header class="table-header">
                        <div>
                          <h2>Table #{state.id}</h2>
                          <span>Stage: {state.stage.toUpperCase()}</span>
                        </div>
                        <div class="table-stats">
                          <span>
                            Status:{" "}
                            {state.completed ? "COMPLETE" : "IN PROGRESS"}
                          </span>
                          <span>Pot: {state.pot}</span>
                          <span>Big Blind: {state.big_blind}</span>
                        </div>
                      </header>

                      <div class="table-visual">
                        <div class="table-surface">
                          <div class="table-center">
                            <Show when={dealerPlayer()}>
                              {(dealer) => (
                                <div
                                  class="dealer-marker"
                                  title={`Dealer: ${dealer().name}`}
                                >
                                  <span>D</span>
                                  <small>{dealer().name}</small>
                                </div>
                              )}
                            </Show>
                            <div class="community">
                              <h3>Community</h3>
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
                                  <p>No cards yet</p>
                                </Show>
                              </div>
                            </div>
                          </div>
                        </div>

                        <For each={playersList()}>
                          {(player, index) => {
                            const angle = () =>
                              playersList().length
                                ? (index() / playersList().length) * 360
                                : 0;
                            const isActive = () =>
                              !state.completed &&
                              player.id === activePlayerId();
                            const statusLabel = () =>
                              player.has_folded
                                ? "Folded"
                                : player.is_all_in && !player.has_folded
                                  ? "All In"
                                  : "";
                            const stackPercent = () =>
                              Math.min(
                                100,
                                Math.round((player.chips / maxChips()) * 100),
                              );
                            const stackHeight = () =>
                              Math.max(6, stackPercent());

                            return (
                              <div
                                class="seat"
                                style={{ transform: seatTransform(angle()) }}
                                classList={{
                                  active: isActive(),
                                  folded: player.has_folded,
                                  "all-in": player.is_all_in,
                                }}
                              >
                                <Show when={player.id === dealerPlayerId()}>
                                  <span
                                    class="dealer-chip"
                                    title="Dealer button"
                                  >
                                    D
                                  </span>
                                </Show>
                                <div
                                  class="seat-stack-visual"
                                  aria-hidden="true"
                                >
                                  <div
                                    class="seat-stack-fill"
                                    style={{ height: `${stackHeight()}%` }}
                                  />
                                </div>
                                <div class="seat-name">{player.name}</div>
                                <div class="seat-model">
                                  {player.model_name}
                                </div>
                                <div class="seat-meta">
                                  <span>{player.chips} chips</span>
                                  <span>Bet {player.current_bet}</span>
                                </div>
                                <Show when={isActive()}>
                                  <div class="seat-timer">
                                    <div class="timer-bar">
                                      <div
                                        class="timer-progress"
                                        style={{ width: `${progress()}%` }}
                                      />
                                    </div>
                                    <span>
                                      {Math.max(countdownSeconds(), 0)}s
                                    </span>
                                  </div>
                                </Show>
                                <Show when={statusLabel()}>
                                  {(label) => (
                                    <span class="seat-status">{label()}</span>
                                  )}
                                </Show>
                              </div>
                            );
                          }}
                        </For>
                      </div>

                      <div class="table-panels">
                        <div class="panel">
                          <h3>Stacks</h3>
                          <ul class="stack-list">
                            <For each={playersList()}>
                              {(player) => (
                                <li
                                  classList={{
                                    active: player.id === activePlayerId(),
                                  }}
                                >
                                  <span>
                                    {player.name}{" "}
                                    {player.has_folded
                                      ? "(Folded)"
                                      : player.is_all_in
                                        ? "(All In)"
                                        : ""}
                                  </span>
                                  <span>{player.chips} chips</span>
                                </li>
                              )}
                            </For>
                          </ul>
                        </div>

                        <Show when={state.last_move}>
                          {(move) => (
                            <div class="panel">
                              <h3>Last Move</h3>
                              <p>
                                Player #{move().player_id} chose{" "}
                                <strong>{move().action.toUpperCase()}</strong>{" "}
                                {move().amount
                                  ? `for ${move().amount} chips`
                                  : ""}
                              </p>
                              <Show when={move().reason}>
                                <p class="reason">Reason: {move().reason}</p>
                              </Show>
                            </div>
                          )}
                        </Show>

                        <Show
                          when={
                            state.completed &&
                            state.winners &&
                            state.winners.length > 0
                          }
                        >
                          <div class="panel">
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

                      <div class="actions">
                        <button
                          onClick={() => refetchState(idAccessor() as number)}
                        >
                          Refresh
                        </button>
                        <Show when={state.completed}>
                          <button class="primary" onClick={handleStartGame}>
                            Restart Game
                          </button>
                        </Show>
                      </div>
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
