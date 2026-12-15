import apps from "./apps"
import assets from "./assets"
import cmd from "./cmd"
import common from "./common"
import doc from "./doc"
import domains from "./domains"
import env from "./env"
import ide from "./ide"
import lang from "./lang"
import login from "./login"
import nav from "./nav"
import nodes from "./nodes"
import ns from "./ns"
import pipelines from "./pipelines"
import profile from "./profile"
import resources from "./resources"
import sandbox from "./sandbox"
import sidebar from "./sidebar"
import users from "./users"
import validation from "./validation"

const translations: Record<string, string> = {
  ...apps,
  ...assets,
  ...cmd,
  ...common,
  ...doc,
  ...domains,
  ...env,
  ...ide,
  ...lang,
  ...login,
  ...nav,
  ...nodes,
  ...ns,
  ...pipelines,
  ...profile,
  ...resources,
  ...sandbox,
  ...sidebar,
  ...users,
  ...validation,
}

export default translations
