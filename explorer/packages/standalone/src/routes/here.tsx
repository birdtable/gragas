// The here view's route, in the standalone build alone: this file is the one
// importer of ../here (layers.yaml, standalone/here).
import { createFileRoute } from "@tanstack/react-router";
import { HerePage } from "../here/here.tsx";

export const Route = createFileRoute("/here")({ component: HerePage });
