const API_BASE =
  import.meta.env.VITE_API_BASE ??
  (typeof window !== "undefined"
    ? `${window.location.protocol}//${window.location.hostname}:8080/api`
    : "/api");

async function handleResponse<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const message = await res.text();
    throw new Error(message || res.statusText);
  }
  return (await res.json()) as T;
}

export interface Player {
  id: number;
  name: string;
  model_name: string;
  starting_chips: number;
  created_at: string;
}

export interface GameSummary {
  id: number;
  status: string;
  pot: number;
  big_blind: number;
  players: Player[];
  created_at: string;
}

export interface TableSnapshot {
  id: number;
  stage: string;
  community_cards: Card[];
  pot: number;
  players: TablePlayer[];
  last_move?: MoveSnapshot;
  winners?: Winner[];
  completed: boolean;
  big_blind: number;
  active_player_id: number;
  dealer_player_id: number;
  turn_start: string;
  turn_deadline: string;
}

export interface Card {
  rank: string;
  suit: string;
}

export interface TablePlayer {
  id: number;
  name: string;
  chips: number;
  current_bet: number;
  has_folded: boolean;
  is_all_in: boolean;
  hand: Card[];
  model_name: string;
}

export interface MoveSnapshot {
  player_id: number;
  action: string;
  amount: number;
  stage: string;
  reason?: string;
}

export interface Winner {
  player_id: number;
  name: string;
}

export async function fetchPlayers() {
  return fetch(`${API_BASE}/players`).then((res) =>
    handleResponse<Player[]>(res),
  );
}

export async function fetchGames() {
  return fetch(`${API_BASE}/games`).then((res) =>
    handleResponse<GameSummary[]>(res),
  );
}

export async function fetchGameState(id: number) {
  return fetch(`${API_BASE}/games/${id}`).then((res) =>
    handleResponse<TableSnapshot>(res),
  );
}

export async function createPlayer(payload: {
  name: string;
  model_name: string;
  starting_chips: number;
}) {
  return fetch(`${API_BASE}/players`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  }).then((res) => handleResponse<Player>(res));
}

export async function createGame(payload: {
  player_ids: number[];
  big_blind: number;
}) {
  return fetch(`${API_BASE}/games`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  }).then((res) => handleResponse<GameSummary>(res));
}

export async function startGame(id: number) {
  return fetch(`${API_BASE}/games/${id}/start`, {
    method: "POST",
  }).then((res) => handleResponse<TableSnapshot>(res));
}
