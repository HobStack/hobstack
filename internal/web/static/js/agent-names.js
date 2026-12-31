// Names proposed for new agents: plain first names, one word each. The same list is in internal/agentnames/names.txt (the
// wizard's analyst picks from it); a Go test keeps the two equal. An agent's name is drawn bold wherever a text has it, so no
// everyday word (Mark, Grace, Will) is here; nor "Raphael", the assistant.
export const AGENT_NAMES = [
  "Ada", "Adela", "Adele", "Adrian", "Agata", "Agnes", "Aida", "Alana", "Alba", "Albert", "Alec", "Alessia", "Alex", "Alice",
  "Alina", "Alma", "Alva", "Amara", "Amelia", "Amir", "Ana", "Anders", "Andrei", "Anika", "Anita", "Anton", "Anya", "Ariel",
  "Arlo", "Arne", "Arno", "Arthur", "Asher", "Astrid", "Aurel", "Axel", "Ayla", "Balint", "Beatrix", "Bella", "Benno", "Berta",
  "Bianca", "Bjorn", "Blanca", "Boris", "Bram", "Bruno", "Bryn", "Callum", "Calvin", "Camila", "Carla", "Carmen", "Casper",
  "Cecilia", "Cedric", "Celia", "Cezar", "Clara", "Clemens", "Cleo", "Conrad", "Cora", "Corina", "Cosima", "Cosmin", "Cyrus",
  "Dagmar", "Damian", "Dana", "Daria", "Dario", "Darius", "Delia", "Demi", "Denis", "Desmond", "Diana", "Diego", "Dimitri", "Dina",
  "Dominic", "Dora", "Dorian", "Doru", "Edgar", "Edith", "Edmund", "Edwin", "Elena", "Eli", "Elias", "Elio", "Elisa", "Ella",
  "Elmer", "Eloise", "Elsa", "Elva", "Emil", "Emilia", "Emma", "Enzo", "Erik", "Erin", "Ernest", "Esme", "Estelle", "Esther",
  "Ethan", "Etta", "Eugen", "Eva", "Evan", "Ewan", "Ezra", "Fabian", "Farah", "Felicia", "Felix", "Fergus", "Filip", "Finn",
  "Fiona", "Flavia", "Flora", "Florin", "Franka", "Freya", "Frida", "Fritz", "Gabriel", "Gemma", "Georgia", "Gerda", "Gideon",
  "Gilda", "Giulia", "Greta", "Gustav", "Gwen", "Hanna", "Hans", "Harold", "Harriet", "Hedda", "Heidi", "Helena", "Helga",
  "Henrik", "Hilda", "Horia", "Hugo", "Ida", "Ignat", "Igor", "Ilinca", "Ilse", "Imani", "Imogen", "Ines", "Ingrid", "Ioana",
  "Irina", "Iris", "Irma", "Isaac", "Isabel", "Isla", "Ivan", "Ivo", "Ivy", "Jakob", "Janek", "Janis", "Jara", "Jasper", "Jelena",
  "Jesper", "Joel", "Johan", "Jonas", "Jorge", "Josef", "Judith", "Julia", "Julian", "Juna", "Juno", "Juri", "Kalina", "Kara",
  "Karim", "Karl", "Karsten", "Kasia", "Katja", "Keira", "Kenji", "Kiara", "Kira", "Klaus", "Klara", "Knut", "Kora", "Laila",
  "Lara", "Lars", "Laszlo", "Laura", "Layla", "Lea", "Leander", "Leif", "Lena", "Leo", "Leon", "Leona", "Leopold", "Levi", "Lia",
  "Liam", "Lidia", "Lila", "Lina", "Linus", "Lionel", "Livia", "Lola", "Lorena", "Lorenzo", "Lotta", "Louis", "Luca", "Lucia",
  "Ludwig", "Luisa", "Luka", "Luna", "Lydia", "Mabel", "Magda", "Maia", "Malin", "Malte", "Manfred", "Mara", "Marcel", "Marek",
  "Margot", "Marin", "Marius", "Marlene", "Marta", "Mateo", "Matilda", "Mats", "Maud", "Maya", "Mia", "Mihai", "Mika", "Mila",
  "Milan", "Milena", "Milo", "Mina", "Mira", "Miriam", "Mirko", "Moira", "Mona", "Moritz", "Nadia", "Naomi", "Natalia", "Nela",
  "Nelson", "Neville", "Nico", "Nadine", "Nikolai", "Nils", "Nina", "Noah", "Noemi", "Nora", "Norbert", "Nuria", "Octavia",
  "Odette", "Odin", "Olaf", "Oleg", "Olga", "Oliver", "Olivia", "Omar", "Orla", "Orson", "Oscar", "Osman", "Otis", "Otto",
  "Ovidiu", "Pablo", "Paloma", "Paula", "Pavel", "Pedro", "Penelope", "Percy", "Petra", "Philippa", "Phoebe", "Pia", "Priya",
  "Quentin", "Quinn", "Radu", "Rafael", "Ralph", "Ramona", "Raul", "Rebeca", "Remus", "Renata", "Rhea", "Rico", "Rita", "Roland",
  "Romy", "Ronja", "Rosalie", "Rowan", "Ruben", "Rufus", "Runa", "Rupert", "Ruth", "Sabina", "Samir", "Samuel", "Sandor", "Sara",
  "Saskia", "Sebastian", "Selma", "Serena", "Sergiu", "Signe", "Silas", "Silvia", "Simona", "Sofia", "Solveig", "Sonja", "Soren",
  "Stefan", "Stella", "Sven", "Svetlana", "Sylvia", "Tabea", "Tamara", "Tania", "Tara", "Tatiana", "Teodor", "Tessa", "Thea",
  "Theo", "Thora", "Tilda", "Tilo", "Timur", "Tina", "Tobias", "Toma", "Tomas", "Tristan", "Tudor", "Ulrich", "Uma", "Una",
  "Ursula", "Valentin", "Valeria", "Vasile", "Vera", "Verena", "Vesna", "Victor", "Vigo", "Viktoria", "Vincent", "Violeta", "Vlad",
  "Walter", "Wanda", "Wilma", "Winona", "Wolfgang", "Xander", "Xenia", "Yara", "Yasmin", "Yelena", "Yuri", "Yusuf", "Yvette",
  "Zara", "Zelda", "Zeno", "Zita", "Zoe", "Zoltan", "Zora",
];

// randomAgentName: a random name that is not already in the team (taken = names, any letter case)
// and is not the current one (avoid), so the "dice" always changes the name. Fallback: "New agent N".
export function randomAgentName(taken = [], avoid = "") {
  const used = new Set([...taken, avoid].map((n) => String(n).trim().toLowerCase()));
  const free = AGENT_NAMES.filter((n) => !used.has(n.toLowerCase()));
  if (free.length) return free[Math.floor(Math.random() * free.length)];
  let name = "New agent";
  for (let i = 2; used.has(name.toLowerCase()); i++) name = `New agent ${i}`;
  return name;
}
